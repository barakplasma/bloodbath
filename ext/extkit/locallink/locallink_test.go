package locallink

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	dir := t.TempDir()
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
		for name, want := range map[string]os.FileMode{"": 0o700, lockName: 0o600, recordName: 0o600} {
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
	if left, _ := filepath.Glob(filepath.Join(dir, DirName, "server.json*")); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
}

// A second server on the folder serves without being recorded, and takes over when the first one ends.
func TestSecondServerTakesOver(t *testing.T) {
	later := retryLater
	retryLater = 20 * time.Millisecond
	t.Cleanup(func() { retryLater = later })
	dir := t.TempDir()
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
	dir := t.TempDir()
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
	for _, record := range []string{"", "{", "{}"} {
		if record != "" {
			os.WriteFile(filepath.Join(own, recordName), []byte(record), 0o600)
		}
		if i, err := Find(dir); i != nil || !errors.Is(err, ErrNoAddress) {
			t.Fatalf("record %q: %+v, %v", record, i, err)
		}
	}
	b, _ := json.Marshal(Info{URL: "http://127.0.0.1:1", PID: 1, Host: hostname()})
	os.WriteFile(filepath.Join(own, recordName), b, 0o600)
	if i, err := Find(dir); err != nil || i == nil {
		t.Fatalf("held: %+v, %v", i, err)
	}
	f.Close()
	if i, err := Find(dir); i != nil || err != nil {
		t.Fatalf("a crashed server's record: %+v, %v", i, err)
	}
	b, _ = json.Marshal(Info{URL: "http://127.0.0.1:1", PID: 1, Host: "another-machine"})
	os.WriteFile(filepath.Join(own, recordName), b, 0o600)
	if i, err := Find(dir); i != nil || err == nil {
		t.Fatalf("another machine's record: %+v, %v; want an error", i, err)
	}
}

func TestLockEndsWithTheProcess(t *testing.T) {
	if dir := os.Getenv("LOCALLINK_TEST_DIR"); dir != "" { // the process that is killed
		serve(t, dir)
		select {}
	}
	dir := t.TempDir()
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
	for _, to := range []string{target, recordName} {
		os.WriteFile(filepath.Join(own, recordName), nil, 0o600)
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
	if err := f.record(&Info{URL: "http://127.0.0.1:1"}); err != nil {
		t.Error(err)
	}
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
