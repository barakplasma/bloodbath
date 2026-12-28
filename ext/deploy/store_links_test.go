//go:build !windows

package deploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// linkTargets are where the app points its link: out of the instance folder, or at its data folder.
var linkTargets = map[string]string{"outside": "../../outside", "data folder": "pb_data"}

// linkFixture is an instance with n files in pb_public/sub, a deploy that changes them all, and target, a folder no
// deploy may touch with files of the same names. link is a link's text to it from pb_public.
func linkFixture(t *testing.T, target string, n int) (f *storeFixture, m Manifest, st *staged, outside, link string) {
	f = newFixture(t)
	outside, link = filepath.Join(f.inst, target), filepath.Join("..", target)
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for i := range n {
		name := fmt.Sprintf("%04d.html", i)
		f.put("pb_public/sub/"+name, "old "+name)
		if err := os.WriteFile(filepath.Join(outside, name), []byte("outside "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		files["pb_public/sub/"+name] = "new " + name
	}
	m = f.manifestOf(files)
	st, err := f.store.stage(m, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f, m, st, outside, link
}

func checkOutside(t *testing.T, outside string, n int) {
	t.Helper()
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != n {
		t.Errorf("the link's target has %d files, want %d", len(entries), n)
	}
	for _, e := range entries {
		if b, _ := os.ReadFile(filepath.Join(outside, e.Name())); string(b) != "outside "+e.Name() {
			t.Fatalf("a deploy changed %s through a link: %q", e.Name(), b)
		}
	}
}

// The app swaps a code folder for a link while a deploy is applied, and leaves it: neither the deploy nor its rollback
// follows the link.
func TestStoreApplyFolderBecomesLink(t *testing.T) {
	const n = 1000
	for name, target := range linkTargets {
		t.Run(name, func(t *testing.T) {
			f, m, st, outside, link := linkFixture(t, target, n)
			sub := filepath.Join(f.inst, "pb_public", "sub")
			swapped := make(chan error, 1)
			go func() {
				for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
					if b, _ := os.ReadFile(filepath.Join(sub, "0000.html")); string(b) != "new 0000.html" {
						continue
					}
					for i := 0; time.Now().Before(deadline); i++ { // the deploy may make the folder again in between
						_ = os.Rename(sub, fmt.Sprintf("%s.moved%d", sub, i))
						if os.Symlink(link, sub) == nil {
							swapped <- nil
							return
						}
					}
				}
				swapped <- fmt.Errorf("the folder was never swapped")
			}()
			_, err := f.store.apply(m, st)
			if serr := <-swapped; serr != nil {
				t.Fatal(serr)
			}
			var ce *ConflictError
			if !errors.As(err, &ce) {
				t.Errorf("apply: %v, want a conflict", err)
			}
			checkOutside(t, outside, n)
			f.tmpEmpty()
		})
	}
}

// The app swaps the folder back and forth, so the link is sometimes there only between a check and the file's move.
func TestStoreApplyFolderFlipsToLink(t *testing.T) {
	const n = 300
	for name, target := range linkTargets {
		t.Run(name, func(t *testing.T) {
			for range 5 {
				f, m, st, outside, link := linkFixture(t, target, n)
				sub := filepath.Join(f.inst, "pb_public", "sub")
				if err := os.Symlink(link, sub+".link"); err != nil {
					t.Fatal(err)
				}
				stop := make(chan struct{})
				var wg sync.WaitGroup
				wg.Go(func() {
					for {
						select {
						case <-stop:
							return
						default:
						}
						_ = os.Rename(sub, sub+".moved")
						_ = os.Rename(sub+".link", sub)
						_ = os.Rename(sub, sub+".link")
						_ = os.Rename(sub+".moved", sub)
					}
				})
				_, err := f.store.apply(m, st)
				close(stop)
				wg.Wait()
				var ce *ConflictError
				if err != nil && !errors.As(err, &ce) {
					t.Errorf("apply: %v, want a conflict", err)
				}
				checkOutside(t, outside, n)
				if t.Failed() {
					return
				}
			}
		})
	}
}

// A replaced node_modules is backed up with whatever the app put in it since the scan: keeping its files for later
// deploys doesn't follow a link there.
func TestStoreKeepDisplacedLinks(t *testing.T) {
	f := newFixture(t)
	f.put("node_modules/a/x.js", "same size")
	f.symlink("a/x.js", "node_modules/link") // has the whole folder replaced
	outside := filepath.Join(filepath.Dir(f.inst), "outside")
	host := filepath.Join(outside, "x.js")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(host, []byte("host file"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := f.manifestOf(map[string]string{"node_modules/b/y.js": "new"})
	st, err := f.store.stage(m, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	mtime := time.Unix(0, st.displaced["node_modules/a/x.js"].mtime)
	if err := os.Chtimes(host, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(f.inst, "node_modules/a")); err != nil {
		t.Fatal(err)
	}
	f.symlink(outside, "node_modules/a")
	if _, err := f.store.apply(m, st); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(host); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("a deploy changed a file through a link: %v %v", fi, err)
	}
}

// The app still has a folder of the replaced node_modules open and changes it while its files are kept: no link gets
// into the blob store.
func TestStoreKeepDisplacedOpenFolder(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "x.js")
	if err := os.WriteFile(outside, []byte("host file"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		f := newFixture(t)
		const n = 50
		for i := range n {
			f.put(fmt.Sprintf("node_modules/a/%d.js", i), fmt.Sprintf("content %d", i))
		}
		f.symlink("a/0.js", "node_modules/link") // has the whole folder replaced
		m := f.manifestOf(map[string]string{"node_modules/b/y.js": "new"})
		st, err := f.store.stage(m, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		open, err := os.OpenRoot(filepath.Join(f.inst, "node_modules/a"))
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			for i := 0; ; i = (i + 1) % n {
				select {
				case <-stop:
					return
				default:
				}
				name := fmt.Sprintf("%d.js", i)
				_ = open.Rename(name, "moved")
				_ = open.Symlink(outside, name)
				_ = open.Rename("moved", name)
			}
		})
		_, err = f.store.apply(m, st)
		close(stop)
		wg.Wait()
		_ = open.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range cached(f.store.blobsDir()) {
			if fi, err := os.Lstat(b.path); err != nil || !fi.Mode().IsRegular() {
				t.Fatalf("the blob store has %s: %v %v", b.name, fi, err)
			}
		}
	}
}

// The app swaps a folder for a named pipe: opening it fails instead of waiting for a writer.
func TestInstDirNamedPipe(t *testing.T) {
	f := newFixture(t)
	f.put("pb_public/sub/x", "x")
	sub := filepath.Join(f.inst, "pb_public", "sub")
	if err := syscall.Mkfifo(sub+".pipe", 0o644); err != nil {
		t.Fatal(err)
	}
	inst, err := openInstDir(f.inst)
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.Rename(sub, sub+".moved")
			_ = os.Rename(sub+".pipe", sub)
			_ = os.Rename(sub, sub+".pipe")
			_ = os.Rename(sub+".moved", sub)
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 10_000 {
			if dir, _, err := inst.parent("pb_public/sub/x", nil); err == nil {
				_ = dir.Close()
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Error("opening a folder hangs")
	}
	close(stop)
	wg.Wait()
}

// A file the app deletes between the scan and the deploy is a conflict, and names no path of the server.
func TestStoreApplyFileGone(t *testing.T) {
	f := newFixture(t)
	f.put("pb_public/a.html", "a")
	f.put("pb_public/b.html", "b")
	m := f.manifestOf(map[string]string{"pb_public/c.html": "c"})
	st, err := f.store.stage(m, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.inst, "pb_public/b.html")); err != nil {
		t.Fatal(err)
	}
	_, err = f.store.apply(m, st)
	var ce *ConflictError
	if !errors.As(err, &ce) || ce.msg != "pb_public/b.html changed during the deploy; deploy again" {
		t.Fatal(err)
	}
	eq(t, "a", f.read("pb_public/a.html"), "a")
	f.tmpEmpty()
}
