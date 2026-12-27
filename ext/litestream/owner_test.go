package litestream

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

// A second process opening the app (a CLI command while the server runs) doesn't swap a staged restore in under the
// server, which still has data.db open; the process that owns the data folder does.
func TestStagedRestoreAppliesOnlyInTheOwner(t *testing.T) {
	dataDir, _ := stagedDir(t, pending{At: time.Now().Add(-time.Hour), StagedAt: time.Now()})
	server, err := lockFile(filepath.Join(dataDir, DirName, ownerLockName)) // another process: the running server
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, DirName, ownerLockName), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	swapped, owner, err := applyIfOwner(dataDir)
	if took := time.Since(start); took > ownerWait/2 {
		t.Fatalf("waited %s for another process's lock", took)
	}
	if err != nil || swapped || owner {
		t.Fatalf("with the server running: swapped %v, owner %v, err %v", swapped, owner, err)
	}
	if got := read(t, filepath.Join(dataDir, "data.db")); got != "current" {
		t.Fatalf("a CLI process swapped the restore in under the server: data.db = %q", got)
	}
	server()
	swapped, owner, err = applyIfOwner(dataDir)
	if err != nil || !swapped || !owner {
		t.Fatalf("once the server stopped: swapped %v, owner %v, err %v", swapped, owner, err)
	}
	if got := read(t, filepath.Join(dataDir, "data.db")); got != "restored" {
		t.Fatalf("data.db = %q, want the restore", got)
	}
	// the same process bootstrapping the app again (an in-process restart) still owns it
	if _, owner, err := applyIfOwner(dataDir); err != nil || !owner {
		t.Fatalf("re-bootstrap in the owning process: owner %v, err %v", owner, err)
	}
	releaseOwner(dataDir)
}

// `litestream restore` in place refuses while another process (the server) holds the data folder.
func TestRestoreRefusesWithAnotherServerRunning(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	os.MkdirAll(filepath.Join(app.DataDir(), DirName), 0o755)
	server, err := lockFile(filepath.Join(app.DataDir(), DirName, ownerLockName))
	if err != nil {
		t.Fatal(err)
	}
	defer server()
	err = (&appHistory{p: New(Config{}), app: app, retention: time.Hour}).Restore(t.Context(), time.Now().Add(-time.Minute))
	if err == nil || !strings.Contains(err.Error(), "server is running") {
		t.Fatalf("restore with the server running: %v", err)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), DirName, pendingName)); !os.IsNotExist(err) {
		t.Fatalf("a restore was staged: %v", err)
	}
}

// A server that starts while another process keeps the history waits for it, then keeps the history itself.
func TestAttachWaitsForTheOwner(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	os.MkdirAll(filepath.Join(app.DataDir(), DirName), 0o755)
	other, err := lockFile(filepath.Join(app.DataDir(), DirName, ownerLockName))
	if err != nil {
		t.Fatal(err)
	}
	a := &appHistory{p: New(Config{}), app: app, retention: time.Hour}
	defer func() { a.detach(); releaseOwner(app.DataDir()) }()
	attached := func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.db != nil }
	if err := a.onServe(&core.ServeEvent{App: app}); err != nil || attached() {
		t.Fatalf("with another owner: attached %v, %v", attached(), err)
	}
	other()
	for end := time.Now().Add(10 * time.Second); !attached(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never attached")
		}
	}
}

// A lock held under this process's own id is waited for only when the app starts: in another container, the process that
// has the data folder can have the same id.
func TestOnlyTheStartWaitsForTheSameID(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, DirName), 0o755)
	path := filepath.Join(dir, DirName, ownerLockName)
	release, err := lockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	if owner, err := claimOwner(dir, false); owner || err != nil {
		t.Fatal(owner, err)
	}
	if d := time.Since(start); d > ownerWait/2 {
		t.Errorf("waited %v", d)
	}
}

// Nothing attaches once the app's work was told to stop.
func TestNoAttachAfterTheEnd(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	a := &appHistory{p: New(Config{}), app: app, retention: time.Hour}
	defer func() { a.detach(); releaseOwner(app.DataDir()) }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.attach(ctx); !errors.Is(err, context.Canceled) || a.db != nil {
		t.Fatalf("attached after the end: %v, %v", a.db != nil, err)
	}
}
