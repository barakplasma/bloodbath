//go:build darwin || linux

package deploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// flip has the app swap what's at path and other, over and over, until the returned func is called.
func flip(t *testing.T, path, other string) (stop func()) {
	t.Helper()
	if err := exchange(path, other); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(200 * time.Microsecond):
				_ = exchange(path, other)
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}
}

// within fails the test if fn takes longer than a hang would.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s hangs", what)
	}
}

const (
	readRounds = 500
	readFiles  = 30
)

// outsideFolder makes target, a folder outside the code set, with files named like the app's and one of its own, and
// a link to it that works from pb_public/sub.
func outsideFolder(t *testing.T, inst, target string) (sub, link string) {
	t.Helper()
	dir := filepath.Join(inst, target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{"secret.html"}
	for i := range readFiles {
		names = append(names, fmt.Sprintf("%d.html", i))
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("outside"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sub = filepath.Join(inst, "pb_public", "sub")
	link = filepath.Join(inst, "sub.link") // not in the code set, where a scan refuses it
	if err := os.Symlink(filepath.Join("..", target), link); err != nil {
		t.Fatal(err)
	}
	return sub, link
}

// The app swaps a code folder for a link during a scan: nothing behind the link is in the result.
func TestStoreScanFolderFlipsToLink(t *testing.T) {
	for name, target := range linkTargets {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			for i := range readFiles {
				f.put(fmt.Sprintf("pb_public/sub/%d.html", i), "a")
			}
			sub, link := outsideFolder(t, f.inst, target)
			stop := flip(t, sub, link)
			defer stop()
			ok := 0
			for range readRounds {
				clear(f.store.hashCache)
				files, _, err := f.store.scan(false)
				var ce *ConflictError
				if err != nil && !errors.As(err, &ce) {
					t.Fatalf("scan: %v, want a conflict", err)
				}
				if err == nil {
					ok++
				}
				for rel, file := range files {
					if file.hash == sha("outside") || file.size == int64(len("outside")) || strings.Contains(rel, "secret") {
						t.Fatalf("the scan has %s (%d bytes) from behind the link", rel, file.size)
					}
				}
			}
			if ok == 0 {
				t.Error("no scan succeeded")
			}
		})
	}
}

// The app swaps a folder for a link during a listing: nothing behind the link is in it.
func TestAPIListFolderFlipsToLink(t *testing.T) {
	for name, target := range linkTargets {
		for _, query := range []string{"path=pb_public&recursive=1", "path=pb_public/sub"} {
			t.Run(name+" "+query, func(t *testing.T) {
				f := newAPIFixture(t)
				for i := range readFiles {
					f.put(fmt.Sprintf("pb_public/sub/%d.html", i), "a")
				}
				sub, link := outsideFolder(t, f.instFile(""), target)
				stop := flip(t, sub, link)
				defer stop()
				for range readRounds {
					r := f.do("GET", Prefix+"/files?"+query, nil)
					if strings.Contains(string(r.raw), "secret") || strings.Contains(string(r.raw), fmt.Sprintf(`"size":%d`, len("outside"))) {
						t.Fatalf("the listing has files from behind the link: %s", r.raw)
					}
					if strings.Contains(string(r.raw), `"path":"pb_public/sub","isDirectory":false`) {
						t.Fatalf("the listing has the link: %s", r.raw)
					}
					if r.status == 500 {
						t.Fatalf("listing: %d %s", r.status, r.raw)
					}
				}
			})
		}
	}
}

// The app swaps a file, or the folder it's in, for a link to its data or for a named pipe during a download: what comes
// is the file or nothing.
func TestAPIDownloadFlips(t *testing.T) {
	for name, tc := range map[string]struct {
		path  string
		other func(path string) error
	}{
		"file to link":   {"pb_public/sub/a.html", func(p string) error { return os.Symlink("../../pb_data/a.html", p) }},
		"file to pipe":   {"pb_public/sub/a.html", func(p string) error { return syscall.Mkfifo(p, 0o644) }},
		"folder to link": {"pb_public/sub", func(p string) error { return os.Symlink("../pb_data", p) }},
	} {
		for _, bundle := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s bundle=%v", name, bundle), func(t *testing.T) {
				f := newAPIFixture(t)
				f.put("pb_public/sub/a.html", "a")
				f.put("pb_data/a.html", "outside")
				other := f.instFile("other")
				if err := tc.other(other); err != nil {
					t.Fatal(err)
				}
				stop := flip(t, f.instFile(tc.path), other)
				defer stop()
				got := 0
				within(t, "the download", func() {
					for range readRounds {
						var r resp
						if bundle {
							r = f.do("POST", Prefix+"/files/bundle", map[string]any{"paths": []string{"pb_public/sub/a.html"}})
						} else {
							r = f.do("GET", Prefix+"/files/raw?path=pb_public/sub/a.html", nil)
						}
						if r.status == 500 {
							t.Errorf("download: %s", r.raw)
							return
						}
						if r.status != 200 {
							continue
						}
						body := string(r.raw)
						if bundle {
							entries, err := decodeBundle(r.raw, 1<<20)
							if err != nil {
								t.Error(err)
								return
							}
							if len(entries) == 0 {
								continue
							}
							body = string(entries[0].data)
						}
						if body != "a" {
							t.Errorf("downloaded %q", body)
							return
						}
						got++
					}
				})
				if got == 0 && !t.Failed() {
					t.Error("no download succeeded")
				}
			})
		}
	}
}

// A bundle's file is read only if it fits in what's left of the bundle.
func TestInstDirReadFileLimit(t *testing.T) {
	f := newFixture(t)
	f.put("pb_public/a.html", "abc")
	f.put("pb_public/empty", "")
	inst, err := openInstDir(f.inst)
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	for _, limit := range []int64{3, 4} {
		if b, err := inst.readFile("pb_public/a.html", limit); err != nil || string(b) != "abc" {
			t.Errorf("limit %d: %q, %v", limit, b, err)
		}
	}
	if _, err := inst.readFile("pb_public/a.html", 2); err != errTooBig {
		t.Errorf("limit 2: %v", err)
	}
	if b, err := inst.readFile("pb_public/empty", 0); err != nil || len(b) != 0 {
		t.Errorf("an empty file: %q, %v", b, err)
	}
}

// A named pipe that's in place of a file isn't downloaded, and doesn't hold up the request.
func TestAPIDownloadNamedPipe(t *testing.T) {
	f := newAPIFixture(t)
	f.put("pb_public/a.html", "a")
	if err := syscall.Mkfifo(f.instFile("pb_public/pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	within(t, "the download", func() {
		if r := f.do("GET", Prefix+"/files/raw?path=pb_public/pipe", nil); r.status != 400 {
			t.Errorf("%d %s", r.status, r.raw)
		}
	})
}

// The app swaps a file for a named pipe during a scan or a stage: neither waits for a writer.
func TestStoreFileFlipsToNamedPipe(t *testing.T) {
	setup := func(t *testing.T) (*storeFixture, func()) {
		f := newFixture(t)
		f.put("pb_public/a.html", "a")
		pipe := filepath.Join(f.inst, "pipe")
		if err := syscall.Mkfifo(pipe, 0o644); err != nil {
			t.Fatal(err)
		}
		return f, flip(t, filepath.Join(f.inst, "pb_public/a.html"), pipe)
	}
	t.Run("scan", func(t *testing.T) {
		f, stop := setup(t)
		defer stop()
		within(t, "the scan", func() {
			for range readRounds {
				clear(f.store.hashCache)
				_, _, err := f.store.scan(false)
				var ce *ConflictError
				if err != nil && !errors.As(err, &ce) {
					t.Errorf("scan: %v, want a conflict", err)
					return
				}
			}
		})
	})
	t.Run("stage", func(t *testing.T) {
		f, stop := setup(t)
		defer stop()
		m := Manifest{"pb_public/a.html": sha("a"), "pb_public/b.html": sha("a")}
		within(t, "the stage", func() {
			for range readRounds {
				st, err := f.store.stage(m, false, nil)
				var ce *ConflictError
				var mb *MissingBlobsError
				if err != nil && !errors.As(err, &ce) && !errors.As(err, &mb) {
					t.Errorf("stage: %v, want a conflict or missing files", err)
					return
				}
				if err == nil {
					_ = os.RemoveAll(st.stagingDir)
				}
			}
		})
		f.tmpEmpty()
	})
}

// The app swaps a file for a link to its data: neither a scan nor a stage reads it.
func TestStoreFileFlipsToLink(t *testing.T) {
	f := newFixture(t)
	f.put("pb_public/a.html", "a")
	f.put("pb_data/data.db", "outside")
	link := filepath.Join(f.inst, "link")
	if err := os.Symlink("../pb_data/data.db", link); err != nil {
		t.Fatal(err)
	}
	stop := flip(t, filepath.Join(f.inst, "pb_public/a.html"), link)
	defer stop()
	scans, stages := 0, 0
	m := Manifest{"pb_public/a.html": sha("a"), "pb_public/b.html": sha("a")}
	for range 4 * readRounds {
		clear(f.store.hashCache)
		files, _, err := f.store.scan(false)
		if err == nil {
			scans++
		}
		if file, ok := files["pb_public/a.html"]; ok && file.hash != sha("a") {
			t.Fatal("the scan has the data file's hash")
		}
		clear(f.store.hashCache)
		if st, err := f.store.stage(m, false, nil); err == nil {
			stages++
			_ = os.RemoveAll(st.stagingDir)
		}
	}
	if scans == 0 || stages == 0 {
		t.Errorf("%d scans and %d stages succeeded", scans, stages)
	}

	// a stage copies only the file the scan saw
	other, err := os.Lstat(f.inst)
	if err != nil {
		t.Fatal(err)
	}
	var ce *ConflictError
	if err := f.store.copyCurrent(currentFile{path: "pb_public/a.html", info: other}, filepath.Join(t.TempDir(), "x")); !errors.As(err, &ce) {
		t.Errorf("copyCurrent: %v, want a conflict", err)
	}
}

// The app saves a file by renaming a new one over it during a scan: that's no conflict.
func TestStoreScanFileReplaced(t *testing.T) {
	f := newFixture(t)
	for i := range 50 {
		f.put(fmt.Sprintf("pb_public/%d.html", i), strings.Repeat("x", 50_000))
	}
	f.put("pb_public/zz.json", "0")
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			case <-time.After(time.Millisecond):
				f.put("zz.tmp", fmt.Sprint(i))
				_ = os.Rename(filepath.Join(f.inst, "zz.tmp"), filepath.Join(f.inst, "pb_public/zz.json"))
			}
		}
	})
	defer wg.Wait()
	defer close(done)
	for range 100 {
		clear(f.store.hashCache)
		if _, _, err := f.store.scan(false); err != nil {
			t.Fatal(err)
		}
	}
}

// A scan keeps the folders on the way down open, so it stops at a depth, and a manifest can't go deeper.
func TestStoreScanDeep(t *testing.T) {
	f := newFixture(t)
	deepest := "pb_public/" + strings.Repeat("d/", maxDepth-1) + "x.html"
	f.put(deepest, "x")
	if _, err := validateManifest(map[string]any{deepest: sha("x")}); err != nil {
		t.Fatal(err)
	}
	var me *ManifestError
	if _, err := validateManifest(map[string]any{"pb_public/d/" + strings.TrimPrefix(deepest, "pb_public/"): sha("x")}); !errors.As(err, &me) {
		t.Fatalf("manifest: %v, want an error", err)
	}
	files, _, err := f.store.scan(false)
	if err != nil || len(files) != 1 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	f.put("pb_public/"+strings.Repeat("d/", maxDepth)+"x.html", "x")
	var ce *ConflictError
	if _, _, err := f.store.scan(false); !errors.As(err, &ce) {
		t.Fatalf("scan: %v, want a conflict", err)
	}
}

// BenchmarkScan scans 5,000 files in 500 folders, hashing them all (cold) or none (cached).
func BenchmarkScan(b *testing.B) {
	root := b.TempDir()
	for i := range 5000 {
		dir := filepath.Join(root, "pb_public", fmt.Sprint(i%10), fmt.Sprint(i%500))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.html", i)), []byte(strings.Repeat("x", 4096)), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	s := newStore(b.TempDir(), root, filepath.Join(root, "pb_data"), nil)
	for _, mode := range []string{"cold", "cached"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				if mode == "cold" {
					clear(s.hashCache)
				}
				if files, _, err := s.scan(false); err != nil || len(files) != 5000 {
					b.Fatal(len(files), err)
				}
			}
		})
	}
}
