package fsv1

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIsReachable(t *testing.T) {
	for _, p := range []string{"pb_hooks/main.pb.js", "pb_public", "package.json", "bun.lock", "patches/x.patch",
		"node_modules/a/index.js", "pb_hooks/node_modules/a.js"} {
		if !IsReachable(p) {
			t.Errorf("%s should be reachable", p)
		}
	}
	for _, p := range []string{"pb_data", "pb_data/data.db", "pb_Data/data.db", "pb_DATA", "pb_data./data.db", "pb_data /x", "pb_data::$INDEX_ALLOCATION/data.db", "pb_Cache/x", "pb_hooks/.GIT/config", "pb_cache", "pb_cache/deploy/blobs/ab/abc", "pb_hooks/.git/config", ".gitignore", "README.md",
		"../etc/passwd", "pb_hooks/../pb_data/data.db", "/pb_hooks/x.js", ""} {
		if IsReachable(p) {
			t.Errorf("%s shouldn't be reachable", p)
		}
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "pb_public"), 0o755)
	if rel, p, err := Resolve(dir, NewDataFolder(filepath.Join(dir, "pb_data")), "/pb_hooks/main.pb.js"); err != nil || rel != "pb_hooks/main.pb.js" || p != filepath.Join(dir, "pb_hooks", "main.pb.js") {
		t.Fatalf("%q %q %v", rel, p, err)
	}
	if _, p, err := Resolve(dir, NewDataFolder(filepath.Join(dir, "pb_data")), ""); err != nil || p != dir {
		t.Fatalf("root: %q %v", p, err)
	}
	var pe *PathError
	if _, _, err := Resolve(dir, NewDataFolder(filepath.Join(dir, "pb_data")), "pb_data/data.db"); !errors.As(err, &pe) {
		t.Fatalf("pb_data: %v", err)
	}
	_ = os.Symlink(t.TempDir(), filepath.Join(dir, "pb_public", "out"))
	if _, _, err := Resolve(dir, NewDataFolder(filepath.Join(dir, "pb_data")), "pb_public/out/x"); !errors.As(err, &pe) || pe.Reason != "crosses a symbolic link" {
		t.Fatalf("symlink: %v", err)
	}
}

func TestLocalRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	running, stops, starts := true, 0, 0
	l := &Local{
		Folder:    func() string { return dir },
		IsRunning: func() bool { return running },
		Stopped: func(ctx context.Context, fn func(context.Context) error) error {
			stops++
			return fn(ctx)
		},
		Start: func(context.Context) error { starts++; return nil },
	}
	applied := 0
	apply := func(context.Context) error { applied++; return nil }
	if startErr, err := l.Restart(ctx, apply); startErr != nil || err != nil || stops != 1 || starts != 1 || applied != 1 {
		t.Fatalf("running: %v %v %d %d %d", startErr, err, stops, starts, applied)
	}
	running = false // held stopped, so no request starts it meanwhile, and not started after
	if _, err := l.Restart(ctx, apply); err != nil || stops != 2 || starts != 1 || applied != 2 {
		t.Fatalf("stopped: %v %d %d %d", err, stops, starts, applied)
	}
	if d, err := l.CacheDir(ctx, "deploy"); err != nil || d != filepath.Join(dir, "pb_cache", "deploy") {
		t.Fatalf("cache: %q %v", d, err)
	}
	if _, err := l.CacheDir(ctx, "../x"); err == nil {
		t.Fatal("bad cache name accepted")
	}
	if _, err := (&Local{Folder: func() string { return "" }}).Dir(ctx); !errors.Is(err, ErrNoFolder) {
		t.Fatal(err)
	}
}

func TestInstances(t *testing.T) {
	ctx := context.Background()
	built := 0
	files := &Instances{
		Known: func(id string) bool { return id == "a" },
		New: func(id string) *Local {
			built++
			return &Local{Folder: func() string { return "/srv/" + id }}
		},
	}
	if _, err := files.Instance(ctx, "b"); !errors.Is(err, ErrNoInstance) {
		t.Fatal(err)
	}
	if _, err := files.Instance(ctx, Self); !errors.Is(err, ErrNoInstance) {
		t.Fatal(err)
	}
	x, _ := files.Instance(ctx, "a")
	y, _ := files.Instance(ctx, "a")
	if x != y || built != 1 {
		t.Fatalf("one FS per instance: %v %d", x == y, built)
	}
}

// pb_cache holds extensions' disposable files: never code, so a deploy never writes, lists or deletes it.
func TestCodePathSkipsCache(t *testing.T) {
	for _, p := range []string{"pb_hooks/main.pb.js", "pb_public/index.html", "pb_custom/x", "package.json", "node_modules/a/index.js"} {
		if !IsCodePath(p) {
			t.Errorf("%s should be code", p)
		}
	}
	for _, p := range []string{"pb_cache", "pb_cache/deploy/blobs/ab/abc", "pb_cache/cache/x", "pb_data/data.db"} {
		if IsCodePath(p) {
			t.Errorf("%s should not be code", p)
		}
	}
	if IsCodeRoot("pb_cache") || IsCodeRoot("pb_data") || !IsCodeRoot("pb_hooks") {
		t.Error("code roots")
	}
}

func TestDataFolder(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "pb_prod")
	for _, f := range []string{"pb_prod/storage/x", "pb_old/data.db", "pb_old/auxiliary.db", "pb_custom/data.db", "pb_hooks/a.js"} {
		_ = os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755)
		_ = os.WriteFile(filepath.Join(dir, f), nil, 0o644)
	}
	if err := os.Symlink(data, filepath.Join(dir, "pb_link")); err != nil {
		t.Skip(err)
	}
	d := NewDataFolder(data)
	for _, p := range []string{"pb_prod", "pb_PROD", "pb_prod/storage/x", "pb_prod/new/x", "pb_link/storage/x", "pb_old/data.db"} {
		if !d.Holds(dir, p) {
			t.Errorf("%s is data", p)
		}
	}
	for _, p := range []string{"pb_hooks/a.js", "pb_hooks/new/a.js", "pb_hooks/a.js/x", "pb_custom/data.db", "pb_new/x", "package.json"} {
		if d.Holds(dir, p) {
			t.Errorf("%s isn't data", p)
		}
	}
	if !d.IsUnder(data) || !d.IsUnder(dir) || d.IsUnder(filepath.Join(dir, "pb_hooks")) || d.IsUnder(filepath.Join(dir, "none")) {
		t.Error("IsUnder")
	}
	if _, _, err := Resolve(dir, d, "pb_prod/storage/x"); err == nil {
		t.Error("resolved a path in the data folder")
	}
	// a data folder that isn't there yet is still known by its name
	if d := NewDataFolder(filepath.Join(dir, "pb_next")); !d.Holds(dir, "pb_next/x") || d.Holds(dir, "pb_hooks/a.js") {
		t.Error("a missing data folder")
	}
}
