package locallink

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

// serve runs a real server for a fresh app on dataDir and returns its app.
func serve(t *testing.T, dataDir string) (core.App, <-chan error) {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dataDir})
	Announce(app)
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		e.InstallerFunc = nil
		return e.Next()
	})
	done := make(chan error, 1)
	go func() { done <- apis.Serve(app, apis.ServeConfig{HttpAddr: "127.0.0.1:0"}) }()
	return app, done
}

func stop(t *testing.T, app core.App, done <-chan error) {
	t.Helper()
	if err := app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ClearBootstrap() }); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// dataDir is a data folder in a project folder of its own.
func dataDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pb_data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// find waits until ok accepts what Find says.
func find(t *testing.T, dir string, done <-chan error, ok func(*Info, error) bool) *Info {
	t.Helper()
	var info *Info
	var err error
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if info, err = Find(dir); ok(info, err) {
			return info
		}
		select {
		case serr := <-done:
			t.Fatalf("the server ended: %v", serr)
		default:
		}
	}
	t.Fatalf("Find: %+v, %v", info, err)
	return nil
}

func running(i *Info, err error) bool { return i != nil && err == nil }

func TestFindARunningServer(t *testing.T) {
	dir := dataDir(t)
	if i, err := Find(dir); i != nil || err != nil {
		t.Fatalf("no server yet: %+v, %v", i, err)
	}
	app, done := serve(t, dir)
	info := find(t, dir, done, running)
	if info.PID != os.Getpid() || info.Started.IsZero() {
		t.Fatalf("info = %+v", info)
	}
	hc := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	res, err := hc.Get(info.URL + "/api/health") // --http 127.0.0.1:0 records the port it got
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s/api/health: %d", info.URL, res.StatusCode)
	}
	if runtime.GOOS != "windows" {
		for name, want := range map[string]os.FileMode{"": 0o700, lockName: 0o600} {
			fi, err := os.Stat(filepath.Join(dir, DirName, name))
			if err != nil || fi.Mode().Perm() != want {
				t.Errorf("%s/%s: mode %v, want %v (%v)", DirName, name, fi.Mode().Perm(), want, err)
			}
		}
	}
	stop(t, app, done)
	if i, err := Find(dir); i != nil || err != nil {
		t.Fatalf("after it ended: %+v, %v", i, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), ProjectDir, FileName+"*")); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(dir), ProjectDir, ".gitignore")); string(b) != FileName+"\n" {
		t.Errorf(".gitignore: %q", b)
	}
}

// A second server on the folder serves without being recorded, and takes over when the first one ends.
func TestSecondServerTakesOver(t *testing.T) {
	later := retryLater
	retryLater = 20 * time.Millisecond
	t.Cleanup(func() { retryLater = later })
	dir := dataDir(t)
	one, oneDone := serve(t, dir)
	first := find(t, dir, oneDone, running)
	two, twoDone := serve(t, dir)
	time.Sleep(200 * time.Millisecond)
	if i, err := Find(dir); err != nil || i == nil || i.URL != first.URL {
		t.Fatalf("with a second server: %+v, %v; want %s", i, err, first.URL)
	}
	stop(t, one, oneDone)
	find(t, dir, twoDone, func(i *Info, err error) bool { return running(i, err) && i.URL != first.URL })
	stop(t, two, twoDone)
}

// A lock without a usable record is a server whose address isn't known, never "not running"; a record without a lock is
// from a server that crashed.
func TestLockDecides(t *testing.T) {
	dir := dataDir(t)
	own := filepath.Join(dir, DirName)
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(own, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if held, err := tryLock(f, true); held || err != nil {
		t.Fatal(held, err)
	}
	link := func(s string) {
		p := filepath.Join(filepath.Dir(dir), ProjectDir)
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, FileName), []byte(s), 0o644)
	}
	entry := func(host, data string) string {
		return fmt.Sprintf(`{"remotes":{"__local__":{"url":"http://127.0.0.1:1","pid":1,"host":%q,"data":%q}}}`, host, data)
	}
	for _, record := range []string{"", "{", "{}", entry(hostname(), "another_data")} {
		link(record)
		if i, err := Find(dir); i != nil || err == nil {
			t.Fatalf("record %q: %+v, %v", record, i, err)
		}
	}
	link(entry(hostname(), filepath.Base(dir))) // from a server that crashed, or from someone else's file
	if i, err := Find(dir); i != nil || !errors.Is(err, ErrNoAddress) {
		t.Fatalf("a link the holder didn't write: %+v, %v", i, err)
	}
	f.Close()
	if i, err := Find(dir); i != nil || err != nil {
		t.Fatalf("a crashed server's record: %+v, %v", i, err)
	}
	link(entry("another-machine", filepath.Base(dir)))
	if i, err := Find(dir); i != nil || err == nil {
		t.Fatalf("another machine's record: %+v, %v; want an error", i, err)
	}
}

func TestLockEndsWithTheProcess(t *testing.T) {
	if dir := os.Getenv("LOCALLINK_TEST_DIR"); dir != "" { // the process that is killed
		serve(t, dir)
		select {}
	}
	dir := dataDir(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockEndsWithTheProcess$")
	cmd.Env = append(os.Environ(), "LOCALLINK_TEST_DIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	info := find(t, dir, nil, running)
	if info.PID != cmd.Process.Pid {
		t.Errorf("pid %d, want %d", info.PID, cmd.Process.Pid)
	}
	cmd.Process.Kill()
	cmd.Wait()
	find(t, dir, nil, func(i *Info, err error) bool { return i == nil && err == nil })
}

// Running the serve hooks without a server, as a test or a host with its own server does, announces nothing.
func TestNoServerNoLock(t *testing.T) {
	dir := t.TempDir()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
	Announce(app)
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("made %s: %v", DirName, err)
	}
}

func TestFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folder modes and links")
	}
	root := t.TempDir()
	own := filepath.Join(root, DirName)
	os.Mkdir(own, 0o755)
	f, err := openFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.root.Close()
	if fi, _ := os.Stat(own); fi.Mode().Perm() != 0o700 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}

	// a lock file that was there may be a second name of a file elsewhere: it's left as it is
	lock := filepath.Join(own, lockName)
	os.WriteFile(lock, nil, 0o640)
	l, err := f.lock()
	if l == nil || err != nil {
		t.Fatal(l, err)
	}
	if fi, _ := os.Stat(lock); fi.Mode().Perm() != 0o640 {
		t.Errorf("the lock file's mode is now %v", fi.Mode().Perm())
	}
	if again, err := f.lock(); again != nil || err != nil {
		t.Errorf("a held lock: %v, %v", again, err)
	}
	l.Close()
	os.Remove(lock)
	target := filepath.Join(root, "target")
	os.WriteFile(target, nil, 0o600)
	for _, to := range []string{target, "other"} {
		os.WriteFile(filepath.Join(own, "other"), nil, 0o600)
		os.Symlink(to, lock)
		if l, err := f.lock(); l != nil || err == nil {
			t.Errorf("locked through a link to %s", to)
		}
		os.Remove(lock)
	}

	// swapped for a link while the server runs: its files still go to the folder it opened
	elsewhere := t.TempDir()
	os.Rename(own, own+".moved")
	os.Symlink(elsewhere, own)
	if l, err := f.lock(); err != nil {
		t.Error(err)
	} else {
		l.Close()
	}
	if es, _ := os.ReadDir(elsewhere); len(es) != 0 {
		t.Errorf("made %v outside the folder", es)
	}
	if _, err := openFolder(root); err == nil {
		t.Error("a link was taken for a folder")
	}
}

func TestLocalURL(t *testing.T) {
	for _, tc := range []struct{ base, addr, want string }{
		{"http://127.0.0.1:0", "127.0.0.1:8090", "http://127.0.0.1:8090"},
		{"http://0.0.0.0:8090", "0.0.0.0:8090", "http://127.0.0.1:8090"},
		{"http://127.0.0.1", "[::]:80", "http://127.0.0.1:80"},
		{"http://[::1]:8090", "[::1]:8090", "http://[::1]:8090"},
		{"https://myapp.example.com", "[::]:443", "https://myapp.example.com"},
	} {
		a, err := net.ResolveTCPAddr("tcp", tc.addr)
		if err != nil {
			t.Fatal(err)
		}
		if got := localURL(tc.base, a); got != tc.want {
			t.Errorf("%s on %s: %s, want %s", tc.base, tc.addr, got, tc.want)
		}
	}
}

func TestBackupLeavesItOut(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	Announce(app)
	for name, h := range map[string]func(*core.BackupEvent) error{
		"create":  func(e *core.BackupEvent) error { return app.OnBackupCreate().Trigger(e) },
		"restore": func(e *core.BackupEvent) error { return app.OnBackupRestore().Trigger(e) },
	} {
		e := &core.BackupEvent{App: app}
		if err := h(e); err != nil {
			t.Fatal(err)
		}
		if len(e.Exclude) != 1 || e.Exclude[0] != DirName {
			t.Errorf("%s: excludes %v", name, e.Exclude)
		}
	}
}

// The file is the user's too: their own remotes and settings stay, and one with a mistake in it is left alone.
func TestLinkKeepsWhatElseIsInTheFile(t *testing.T) {
	dir := dataDir(t)
	p := filepath.Join(filepath.Dir(dir), ProjectDir)
	os.Mkdir(p, 0o755)
	file := filepath.Join(p, FileName)
	os.WriteFile(file, []byte(`{"note":"mine","remotes":{"box":{"url":"http://box"}}}`), 0o644)
	os.WriteFile(filepath.Join(p, ".gitignore"), []byte("x"), 0o644)
	pr, err := openProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer pr.root.Close()
	if err := pr.set(&Info{URL: "http://127.0.0.1:1", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	if i, err := readLink(dir); err != nil || i.URL != "http://127.0.0.1:1" {
		t.Fatalf("link: %+v, %v", i, err)
	}
	if i, _ := readLink(dir + "2"); i.URL != "" {
		t.Error("taken for the link of the data folder beside it")
	}
	if b, _ := os.ReadFile(filepath.Join(p, ".gitignore")); string(b) != "x\n"+FileName+"\n" {
		t.Errorf(".gitignore: %q", b)
	}
	if err := pr.set(nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "http://box") || !strings.Contains(string(b), "mine") || strings.Contains(string(b), Remote) {
		t.Errorf("after: %s", b)
	}
	os.WriteFile(file, []byte("{oops"), 0o644)
	if err := pr.set(&Info{URL: "http://127.0.0.1:1"}); err == nil {
		t.Error("overwrote a file it can't read")
	}
	if runtime.GOOS != "windows" {
		os.Remove(file)
		target := filepath.Join(t.TempDir(), "target")
		os.WriteFile(target, []byte("{}"), 0o644)
		os.Symlink(target, file)
		if err := pr.set(&Info{URL: "http://127.0.0.1:1"}); err == nil {
			t.Error("wrote through a link")
		}
	}
}

// A command that holds the lock is no server to call, and its app doesn't link itself.
func TestHold(t *testing.T) {
	dir := dataDir(t)
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
	release, ok, err := Hold(app, dir)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, ok, err := Hold(app, dir); ok || err != nil {
		t.Errorf("held twice: %v, %v", ok, err)
	}
	if i, err := Find(dir); i != nil || !errors.Is(err, ErrNoAddress) {
		t.Errorf("held by a command: %+v, %v", i, err)
	}
	release()
	if i, err := Find(dir); i != nil || err != nil {
		t.Errorf("after: %+v, %v", i, err)
	}
}

// Taking the lock ends the link of whoever had it before, whether a command or a server takes it.
func TestOldLinkIsNotFollowed(t *testing.T) {
	dir := dataDir(t)
	f, err := openFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := f.newID("http://127.0.0.1:1")
	f.root.Close()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(filepath.Dir(dir), ProjectDir)
	os.MkdirAll(p, 0o755)
	left := fmt.Sprintf(`{"remotes":{"__local__":{"url":"http://127.0.0.1:1","pid":1,"host":%q,"data":"pb_data","id":%q}}}`, hostname(), id)
	if err := os.WriteFile(filepath.Join(p, FileName), []byte(left), 0o644); err != nil {
		t.Fatal(err)
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
	release, ok, err := Hold(app, dir)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if i, err := Find(dir); i != nil || !errors.Is(err, ErrNoAddress) {
		t.Errorf("while a command holds the lock: %+v, %v", i, err)
	}
	release()
}

// The link's file may be writable by others, and the id in it can be read: a link to another URL isn't followed.
func TestLinkToAnotherURLIsNotFollowed(t *testing.T) {
	dir := dataDir(t)
	app, done := serve(t, dir)
	defer stop(t, app, done)
	info := find(t, dir, done, running)
	file := filepath.Join(filepath.Dir(dir), ProjectDir, FileName)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(b), info.URL, "http://127.0.0.1:1", 1)
	if changed == string(b) {
		t.Fatalf("no %s in %s", info.URL, b)
	}
	if err := os.WriteFile(file, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if i, err := Find(dir); i != nil || !errors.Is(err, ErrNoAddress) {
		t.Fatalf("with the URL changed: %+v, %v", i, err)
	}
}
