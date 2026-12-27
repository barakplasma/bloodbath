// Package locallink is the link a running `serve` leaves for the commands in its folder: the remote named __local__.
//
// A single app's `serve` writes its URL to .pocketbase/remotes.local.json next to the data folder, and holds a lock in
// pb_data/.server for as long as it runs ([Announce]); a command asks with [Find]. The lock goes with the process, so
// the link a crashed server left isn't taken for a running one. The link holds no credential: a command signs in as it
// does to any other remote. A command that runs with no server holds the lock itself ([Hold]). A host's instances
// (ext/pocker, ext/docker) have no server of their own and announce nothing.
package locallink

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"pocketone.dev/ext/extkit"
)

// DirName is the folder in the data folder that holds the lock. Only the server's user can open it (on Windows,
// whoever can open the data folder).
const DirName = ".server"

const lockName = "lock"

// idName holds a random id, which the holder of the lock also writes into the link, and the server's URL. Whoever takes
// the lock removes the old one first, so the link of a crashed server isn't followed. Others may be able to write the
// link's file but not this one, so neither is a link to any other URL, even with the id copied.
const idName = "id"

// Info is what a running server records.
type Info struct {
	URL     string    `json:"url"` // reachable from this machine: a server on every address is recorded as 127.0.0.1
	PID     int       `json:"pid"`
	Host    string    `json:"host"`              // the machine (or container) it runs on
	Version string    `json:"version,omitempty"` // PocketOne's
	Data    string    `json:"data"`              // its data folder's name
	Started time.Time `json:"started"`
	ID      string    `json:"id"` // the one in the lock's folder
}

// ErrNoAddress is [Find]'s error for a server that is running but whose address isn't recorded: it's starting or
// stopping, or it's a command that runs the app for itself, or it couldn't write the link.
var ErrNoAddress = errors.New("a server is running on this data folder, but its address isn't known (it may be starting or stopping)")

// Find returns the server running on dataDir, or nil when there is none. An error means it can't tell; never take that
// for "not running".
func Find(dataDir string) (*Info, error) {
	dir := filepath.Join(dataDir, DirName)
	f, err := openExisting(filepath.Join(dir, lockName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("can't tell whether a server is running on %s: only the user that ran it can open %s (if none is running, delete that folder)", dataDir, dir)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	held, err := tryLock(f, false)
	if err != nil {
		return nil, fmt.Errorf("can't tell whether a server is running on %s: %w", dataDir, err)
	}
	info, err := readLink(dataDir)
	if err != nil {
		return nil, err
	}
	if held && info.URL != "" {
		id, err := readID(dir)
		if err != nil {
			return nil, err
		}
		if info.ID == "" || id != idRecord(info.ID, info.URL) {
			return nil, ErrNoAddress
		}
		return &info, nil
	}
	switch {
	case held:
		return nil, ErrNoAddress
	case info.URL != "" && info.Host != hostname():
		// a shared folder: a lock taken on another machine, or in a container, may not show here
		return nil, fmt.Errorf("can't tell whether the server on %s that used %s is still running; if it isn't, remove %s from %s/%s",
			info.Host, dataDir, Remote, ProjectDir, FileName)
	}
	return nil, nil // whatever is linked is a server on this machine that crashed
}

// Hold takes dataDir's lock for a command that is about to serve app for itself, and marks app so [Announce] leaves it
// alone and extensions start no work that outlives the command ([extkit.OneCommand]). ok is false while another process
// has the lock. The lock lasts until release.
func Hold(app core.App, dataDir string) (release func(), ok bool, err error) {
	f, err := openFolder(dataDir)
	if err != nil {
		return nil, false, err
	}
	lock, err := f.lock()
	if lock == nil {
		f.root.Close()
		return nil, false, err
	}
	extkit.SetOneCommand(app)
	return func() { lock.Close(); f.root.Close() }, true, nil
}

// How often a server tries for a lock it didn't get: closely at first (the process it replaced in a restart, or a Find,
// has it for a moment), then now and then (a second server on the folder takes over when the first one ends).
var (
	retrySoon  = 20 * time.Millisecond
	retrySoonN = 50
	retryLater = 250 * time.Millisecond
)

// Announce makes app's server hold the lock from its start until it terminates, and link itself once it accepts
// connections. A server that can't (a file system without locks) logs why and serves all the same. Call it once, on an
// app that is the only one in its process.
func Announce(app core.App) {
	exclude := func(e *core.BackupEvent) error {
		e.Exclude = append(e.Exclude, DirName)
		return e.Next()
	}
	app.OnBackupCreate().BindFunc(exclude)
	app.OnBackupRestore().BindFunc(exclude)

	a := &announcer{}
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Id:       "p1LocalLink",
		Priority: -999, // before other extensions start their work, so a command sees a server that is starting
		Func: func(e *core.ServeEvent) error {
			if e.Server == nil || extkit.OneCommand(e.App) {
				return e.Next() // only the routes are wanted (a test, a host with its own server): nothing listens; or a command holds the lock
			}
			ctx, cancel := context.WithCancel(context.Background())
			a.start(ctx, cancel, e.App.DataDir(), func(err error) {
				e.App.Logger().Warn("pocketone commands can't see this server", "error", err)
			})
			if err := e.Next(); err != nil {
				a.stop()
				return err
			}
			a.watch(e)
			return nil
		},
	})
	app.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		Id:       "p1LocalLink",
		Priority: -2000, // around everything that still works on the data folder (ext/standard closes stores at -1000)
		Func: func(e *core.TerminateEvent) error {
			a.forget() // a restart replaces the process inside Next, so the record goes first
			err := e.Next()
			a.stop()
			return err
		},
	})
}

type announcer struct {
	mu      sync.Mutex
	dataDir string
	cancel  context.CancelFunc
	lock    *os.File // held while not nil
	folder  *folder  // open while the lock is held
	linked  bool     // the link in the project folder is this server's
	info    *Info    // set once the server accepts connections
}

// start takes the lock, now or as soon as it's free.
func (a *announcer) start(ctx context.Context, cancel context.CancelFunc, dataDir string, warn func(error)) {
	a.mu.Lock()
	a.dataDir, a.cancel = dataDir, cancel
	a.mu.Unlock()
	got, err := a.claim(ctx)
	if err != nil {
		warn(err)
		return
	}
	if got {
		return
	}
	go func() {
		defer extkit.Recover(nil, "locallink: lock")
		for n := 0; ; n++ {
			wait := retryLater
			if n < retrySoonN {
				wait = retrySoon
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			if got, err := a.claim(ctx); err != nil {
				warn(err)
				return
			} else if got {
				return
			}
		}
	}()
}

// claim takes the lock if nobody has it, and records the address if it's known already.
func (a *announcer) claim(ctx context.Context) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	f, err := openFolder(a.dataDir)
	if err != nil {
		return false, err
	}
	lock, err := f.lock()
	if lock == nil {
		f.root.Close()
		return false, err
	}
	a.folder, a.lock = f, lock
	return true, a.write()
}

// watch records the address once the server accepts connections. Both functions run after the port is open: the banner
// gets the scheme and a certificate's domain, BaseContext the listener itself (the port of `--http 127.0.0.1:0`).
func (a *announcer) watch(e *core.ServeEvent) {
	app, server := e.App, e.Server
	var base string
	banner := e.StartBannerFunc
	e.StartBannerFunc = func(baseURL string) {
		base = baseURL
		if banner != nil {
			banner(baseURL)
		}
	}
	baseContext := server.BaseContext
	server.BaseContext = func(l net.Listener) context.Context {
		a.mu.Lock()
		a.info = &Info{URL: localURL(base, l.Addr()), PID: os.Getpid(), Host: hostname(), Version: extkit.Version, Started: time.Now().UTC().Truncate(time.Second)}
		err := a.write()
		a.mu.Unlock()
		if err != nil {
			app.Logger().Warn("pocketone commands can't see this server's address", "error", err)
		}
		if baseContext != nil {
			return baseContext(l)
		}
		return context.Background()
	}
}

// write links the server, when it's known and the lock is this server's. The caller holds mu.
func (a *announcer) write() error {
	if a.lock == nil || a.info == nil {
		return nil
	}
	p, err := openProject(a.dataDir)
	if err != nil {
		return err
	}
	defer p.root.Close()
	if a.info.ID, err = a.folder.newID(a.info.URL); err != nil {
		return err
	}
	if err := p.set(a.info); err != nil {
		return err
	}
	a.linked = true
	return nil
}

// forget removes the link; the lock stays, so commands know the server is still there.
func (a *announcer) forget() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.info = nil
	if a.linked {
		a.linked = false
		_ = a.folder.dropID()
		if p, err := openProject(a.dataDir); err == nil {
			_ = p.set(nil)
			p.root.Close()
		}
	}
}

// stop gives the lock up, or stops trying for it.
func (a *announcer) stop() {
	a.forget()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
	if a.lock != nil {
		a.lock.Close()
		a.folder.root.Close()
		a.lock, a.folder = nil, nil
	}
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

// localURL is where this machine reaches a server: base (PocketBase's own URL for it) with a certificate's domain, or
// the address it listens on.
func localURL(base string, addr net.Addr) string {
	if u, err := url.Parse(base); err == nil && u.Scheme == "https" {
		return base
	}
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return base
	}
	ip := tcp.IP
	if ip.IsUnspecified() || ip == nil {
		ip = net.IPv4(127, 0, 0, 1) // Go's wildcard listener takes IPv4 too
	}
	return "http://" + net.JoinHostPort(ip.String(), fmt.Sprint(tcp.Port))
}
