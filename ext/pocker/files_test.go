package pocker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"pocketone.dev/ext/contracts/instance/source/v1/sourcetest"
	"pocketone.dev/ext/extkit"
)

// An instance's cache is in the host's pb_cache (instances/<id>) when the host set one, else in its own folder.
func TestHostedCacheDir(t *testing.T) {
	root := t.TempDir()
	dirOf := func(id string) (string, bool) { return filepath.Join(root, id), true }
	host := extkit.NewScope("multisite")
	host.SetCacheRoot(filepath.Join(root, "pb_cache"))
	if d := hostedCacheDir(host, "abc", dirOf, "deploy"); d != filepath.Join(root, "pb_cache", "instances", "abc", "deploy") {
		t.Fatalf("hoisted: %s", d)
	}
	if d := hostedCacheDir(extkit.NewScope("multisite"), "abc", dirOf, "deploy"); d != filepath.Join(root, "abc", "pb_cache", "deploy") {
		t.Fatalf("no host root: %s", d)
	}
	if d := hostedCacheDir(nil, "abc", dirOf, "deploy"); d != filepath.Join(root, "abc", "pb_cache", "deploy") {
		t.Fatalf("no host: %s", d)
	}
}

// A change to an instance that something else holds stopped (a restart, a restore) waits for it, and requests wait for
// both. The instance isn't started for it.
func TestFilesRestartWaitsForHold(t *testing.T) {
	ctx := context.Background()
	m := NewManager(sourcetest.ScopeOf(Instance{ID: "abc", Hosts: []string{"abc.example.com"}}), ManagerOptions{PBRoot: t.TempDir(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go m.Run(runCtx)
	defer m.Shutdown()
	for deadline := time.Now().Add(5 * time.Second); !m.Ready(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never ready")
		}
	}
	f, err := m.Files().Instance(ctx, "abc")
	if err != nil {
		t.Fatal(err)
	}
	order := make(chan string, 2)
	holding := make(chan struct{})
	go func() {
		_ = m.WithInstanceStopped(ctx, "abc", func(string) error {
			close(holding)
			time.Sleep(50 * time.Millisecond)
			order <- "other"
			return nil
		})
	}()
	<-holding
	startErr, err := f.Restart(ctx, func(context.Context) error {
		order <- "change"
		inst, _ := m.dir.Get("abc")
		if _, err := m.app(inst); err == nil {
			t.Error("started during the change")
		}
		return nil
	})
	if startErr != nil || err != nil || <-order != "other" || m.Running("abc") {
		t.Fatalf("%v %v", startErr, err)
	}
}

// A change stops an app that started while the change waited for another one, and starts it again after.
func TestFilesRestartStartsWhatItStopped(t *testing.T) {
	ctx := context.Background()
	m := NewManager(sourcetest.ScopeOf(Instance{ID: "abc", Hosts: []string{"abc.example.com"}}), ManagerOptions{Standard: testStandard, PBRoot: t.TempDir(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go m.Run(runCtx)
	defer m.Shutdown()
	for deadline := time.Now().Add(5 * time.Second); !m.Ready(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never ready")
		}
	}
	f, err := m.Files().Instance(ctx, "abc")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	// the app starts in the wait: the slot is there once the hold ends
	go func() {
		_ = m.WithInstanceStopped(ctx, "abc", func(string) error {
			close(started)
			time.Sleep(50 * time.Millisecond)
			m.mu.Lock()
			slot := &appSlot{done: make(chan struct{}), err: errors.New("starting")}
			close(slot.done)
			m.apps["abc"] = slot
			m.mu.Unlock()
			return nil
		})
	}()
	<-started
	if m.Running("abc") {
		t.Fatal("running while held")
	}
	if startErr, err := f.Restart(ctx, nil); startErr != nil || err != nil {
		t.Fatalf("%v %v", startErr, err)
	}
	if !m.Running("abc") {
		t.Fatal("the app it stopped isn't running again")
	}
}
