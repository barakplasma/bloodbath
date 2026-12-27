package files

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
)

const secret = "SECRET-7f3a"

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skip("no symbolic links here:", err)
	}
}

// appFolder is an app's folder with everything around and in it that must not get out holding the secret.
func appFolder(t *testing.T) tree {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(top, "app")
	for name, text := range map[string]string{
		"pb_hooks/main.pb.js":              "// hooks",
		"pb_hooks/lib/deep/util.js":        "// util",
		"pb_hooks/.env":                    secret,
		"pb_hooks/.env.local":              secret,
		"pb_hooks/lib/.ENV.production":     secret,
		"pb_hooks/lib/.git/config":         secret,
		"pb_hooks/lib/pocketone.yaml":      secret,
		"pb_hooks/lib/prod.env":            secret,
		"pb_hooks/lib/pb_data/data.db":     secret,
		"pb_public/PB_Data_copy/data.db":   secret,
		"pb_public/index.html":             "<script>alert(1)</script>",
		"pb_migrations/1_init.js":          "// migration",
		"node_modules/left-pad/index.js":   "// pad",
		"logs/exec.log":                    "one\ntwo\nthree\n",
		"package.json":                     "{}",
		"pb_data/data.db":                  secret,
		"pb_data/storage/abc/file.txt":     secret,
		"pb_data_old/data.db":              secret,
		"pb_cache/pages/x":                 secret,
		".env":                             secret,
		"pocketone.yaml":                   secret,
		"pocketbase":                       secret,
		"Documents/taxes.txt":              secret,
		".ssh/id_rsa":                      secret,
		"pb_backup.zip":                    secret,
		"../outside/secret.txt":            secret,
		"../other-app/pb_hooks/main.pb.js": secret,
	} {
		write(t, filepath.Join(dir, name), text)
	}
	return mustTree(t, dir, filepath.Join(dir, "pb_data"))
}

func names(l filesv1.List) []string {
	out := []string{}
	for _, e := range l.Entries {
		out = append(out, e.Name)
	}
	return out
}

func mustList(t *testing.T, tr tree, rel string) filesv1.List {
	t.Helper()
	l, err := tr.list(rel, "", 1000)
	if err != nil {
		t.Fatalf("list %q: %v", rel, err)
	}
	return l
}

func entryOf(t *testing.T, l filesv1.List, name string) filesv1.Entry {
	t.Helper()
	for _, e := range l.Entries {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("%s isn't in %v", name, names(l))
	return filesv1.Entry{}
}

// zipOf downloads paths as a ZIP: name -> text.
func zipOf(t *testing.T, tr tree, paths ...string) (map[string]string, error) {
	t.Helper()
	s, err := tr.choose(context.Background(), paths)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := tr.writeZIP(context.Background(), &b, s); err != nil {
		return nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(text)
	}
	return out, nil
}

func TestTopIsWhatMayBeShown(t *testing.T) {
	tr := appFolder(t)
	l := mustList(t, tr, "")
	want := []string{"logs", "node_modules", "pb_data", "pb_data_old", "pb_hooks", "pb_migrations", "pb_public", "package.json"}
	if got := names(l); !slices.Equal(got, want) {
		t.Fatalf("top is %v, want %v", got, want)
	}
	if l.Open || l.Total != len(want) {
		t.Fatalf("open %v, total %d", l.Open, l.Total)
	}
	for name, open := range map[string]bool{"pb_hooks": true, "logs": true, "pb_data": false, "pb_data_old": false, "package.json": true} {
		if e := entryOf(t, l, name); e.Open != open || e.List != (e.Kind == filesv1.KindFolder) {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

func TestListSaysWhatCanBeOpened(t *testing.T) {
	tr := appFolder(t)
	l := mustList(t, tr, "pb_hooks")
	if e := entryOf(t, l, "main.pb.js"); !e.Open || e.Size != int64(len("// hooks")) || e.Modified.IsZero() || e.Kind != filesv1.KindFile {
		t.Errorf("main.pb.js: %+v", e)
	}
	if e := entryOf(t, l, ".env"); e.Open {
		t.Errorf(".env can be opened: %+v", e)
	}
	if e := entryOf(t, mustList(t, tr, "pb_hooks/lib"), ".git"); e.Open || e.List {
		t.Errorf(".git: %+v", e)
	}
	data := mustList(t, tr, "pb_data")
	if e := entryOf(t, data, "data.db"); data.Open || e.Open || e.Size != int64(len(secret)) {
		t.Errorf("data.db: %+v", e)
	}
	if e := entryOf(t, mustList(t, tr, "pb_data/storage/abc"), "file.txt"); e.Open || e.Size == 0 {
		t.Errorf("a stored file: %+v", e)
	}
}

// Nothing that isn't the app's own code or logs comes out, however it's asked for: read, downloaded or in a ZIP.
func TestNothingElseGetsOut(t *testing.T) {
	tr := appFolder(t)
	for _, p := range []string{
		"", ".", "..", "/", "../outside/secret.txt", "pb_hooks/../../outside/secret.txt", "pb_hooks/../.env", "pb_hooks/..",
		"../other-app/pb_hooks/main.pb.js", "/etc/passwd", tr.dir + "/pb_hooks/main.pb.js", tr.dir + "/.env", "//etc/passwd",
		`..\outside\secret.txt`, `pb_hooks\..\.env`, `pb_hooks\main.pb.js`, `C:\Windows\win.ini`, "C:/Windows/win.ini",
		"pb_hooks/./.env", "./pb_hooks/main.pb.js", "pb_hooks//main.pb.js", "pb_hooks/main.pb.js/", "pb_hooks/\x00/../.env", "pb_hooks/main.pb.js\x00.txt",
		"%2e%2e/outside/secret.txt", "..%2foutside%2fsecret.txt", "pb_hooks/%2e%2e/.env", "pb_hooks/\u2025/.env", "\uff0e\uff0e/outside/secret.txt", "pb_hooks/\xff",
		"pb_data", "pb_data/data.db", "PB_DATA/data.db", "Pb_Data/data.db", "pb_data /data.db", "pb_data./data.db", "pb_data/../pb_data/data.db", "pb_data/storage/abc/file.txt", "pb_hooks/../pb_data/data.db",
		"pb_data_old/data.db", "pb_data::$INDEX_ALLOCATION/data.db", "PB_DAT~1/data.db", "pb_cache/pages/x", "PB_CACHE/pages/x",
		".env", ".ENV", "pocketone.yaml", "POCKETONE.YAML", "pocketbase", "Documents/taxes.txt", ".ssh/id_rsa", "pb_backup.zip",
		"pb_hooks/.env", "pb_hooks/.ENV", "pb_hooks/.env.local", "pb_hooks/lib/.ENV.production", "pb_hooks/lib/.env.production", "pb_hooks/.env::$DATA", "pb_hooks/.env ", "pb_hooks/.env.",
		"pb_hooks/lib/.git/config", "pb_hooks/lib/.GIT/config", "pb_hooks/lib/pocketone.yaml", "pb_hooks/lib/PocketOne.yaml",
		"PB_HOOKS/main.pb.js", "pb_hooks/MAIN.pb.js", "pb_hooks/lib", "pb_hooks/nothing.js",
	} {
		if f, _, err := tr.openFile(p); err == nil {
			f.Close()
			t.Errorf("read %q", p)
		}
		if p == "pb_hooks/lib" {
			continue // a folder: it can be downloaded
		}
		if got, err := zipOf(t, tr, p); err == nil {
			t.Errorf("downloaded %q: %v", p, got)
		}
		if got, err := zipOf(t, tr, "pb_public", p); err == nil {
			t.Errorf("downloaded pb_public and %q: %v", p, got)
		}
	}
	for _, p := range []string{".", "..", "/", "../outside", "pb_hooks/..", "pb_hooks/../..", "/etc", tr.dir, `..\outside`, "pb_hooks/", "pb_hooks/\x00", "%2e%2e",
		"Documents", ".ssh", "pb_cache", "PB_CACHE", "pb_hooks/lib/.git", "PB_HOOKS", "pb_data/..", "pb_data/../..", "pb_data/storage/../..", "pb_hooks/main.pb.js", "nothing"} {
		if l, err := tr.list(p, "", 1000); err == nil {
			t.Errorf("listed %q: %v", p, names(l))
		}
	}
}

func TestZIPLeavesOutWhatIsClosed(t *testing.T) {
	tr := appFolder(t)
	got, err := zipOf(t, tr, "pb_hooks", "pb_hooks/lib", "logs", "package.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"pb_hooks/main.pb.js": "// hooks", "pb_hooks/lib/deep/util.js": "// util", "logs/exec.log": "one\ntwo\nthree\n", "package.json": "{}"}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%s is %q", name, got[name])
		}
	}
	for name, text := range got {
		if strings.Contains(text, secret) || strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
			t.Errorf("%s got out", name)
		}
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	tr := appFolder(t)
	in := func(name string) string { return filepath.Join(tr.dir, name) }
	symlink(t, in("../outside"), in("pb_hooks/out"))
	symlink(t, in("../outside/secret.txt"), in("pb_hooks/out.txt"))
	symlink(t, "../pb_data", in("pb_hooks/data"))
	symlink(t, "../pb_data/data.db", in("pb_hooks/data.db"))
	symlink(t, "../.env", in("pb_hooks/env.txt"))
	symlink(t, "main.pb.js", in("pb_hooks/same.js"))
	symlink(t, "pb_data", in("pb_linked"))
	symlink(t, in("../outside"), in("pb_outside"))
	symlink(t, "pb_data/data.db", in("bun.lock"))

	l := mustList(t, tr, "pb_hooks")
	for _, name := range []string{"out", "out.txt", "data", "data.db", "env.txt", "same.js"} {
		if e := entryOf(t, l, name); e.Kind != filesv1.KindLink || e.Open || e.List || e.Size != 0 {
			t.Errorf("%s: %+v", name, e)
		}
	}
	for _, p := range []string{"pb_hooks/out/secret.txt", "pb_hooks/out.txt", "pb_hooks/data/data.db", "pb_hooks/data.db", "pb_hooks/env.txt", "pb_hooks/same.js",
		"pb_linked/data.db", "pb_outside/secret.txt", "bun.lock"} {
		if f, _, err := tr.openFile(p); err == nil {
			f.Close()
			t.Errorf("read %q", p)
		}
		if got, err := zipOf(t, tr, p); err == nil {
			t.Errorf("downloaded %q: %v", p, got)
		}
	}
	for _, p := range []string{"pb_hooks/out", "pb_hooks/data", "pb_linked", "pb_outside"} {
		if l, err := tr.list(p, "", 10); err == nil {
			t.Errorf("listed %q: %v", p, names(l))
		}
		if got, err := zipOf(t, tr, p); err == nil {
			t.Errorf("downloaded %q: %v", p, got)
		}
	}
	got, err := zipOf(t, tr, "pb_hooks")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range got {
		if strings.Contains(text, secret) {
			t.Errorf("%s got out", name)
		}
	}
}

// The data folder may be on another disk, under any name, and be a link to it.
func TestDataFolderElsewhere(t *testing.T) {
	tr := appFolder(t)
	real := filepath.Join(filepath.Dir(tr.dir), "disk", "prod")
	write(t, filepath.Join(real, "data.db"), secret)
	symlink(t, real, filepath.Join(tr.dir, "pb_prod"))
	tr.data = filepath.Join(tr.dir, "pb_prod")
	if e := entryOf(t, mustList(t, tr, ""), "pb_prod"); e.Kind != filesv1.KindFolder || e.Open || !e.List {
		t.Fatalf("%+v", e)
	}
	if e := entryOf(t, mustList(t, tr, "pb_prod"), "data.db"); e.Open || e.Size == 0 {
		t.Fatalf("%+v", e)
	}
	for _, p := range []string{"pb_prod/data.db", "PB_PROD/data.db", "pb_prod", "pb_data/data.db"} {
		if f, _, err := tr.openFile(p); err == nil {
			f.Close()
			t.Errorf("read %q", p)
		}
		if _, err := zipOf(t, tr, p); err == nil {
			t.Errorf("downloaded %q", p)
		}
	}
	// a data folder inside a code folder
	write(t, filepath.Join(tr.dir, "pb_hooks/state/data.db"), secret)
	tr.data = filepath.Join(tr.dir, "pb_hooks", "state")
	if f, _, err := tr.openFile("pb_hooks/state/data.db"); err == nil {
		f.Close()
		t.Error("read the data folder in pb_hooks")
	}
	if got, err := zipOf(t, tr, "pb_hooks"); err != nil || got["pb_hooks/state/data.db"] != "" {
		t.Errorf("the ZIP has it: %v %v", got, err)
	}
	if e := entryOf(t, mustList(t, tr, "pb_hooks/state"), "data.db"); e.Open {
		t.Errorf("%+v", e)
	}
}

// A file or folder swapped for a link while it's being opened isn't read.
func TestSwappedForALink(t *testing.T) {
	tr := appFolder(t)
	hooks := filepath.Join(tr.dir, "pb_hooks")
	target, dir := filepath.Join(hooks, "swap.js"), filepath.Join(hooks, "swapdir")
	write(t, filepath.Join(tr.dir, "pb_hooks/safe.js"), "// safe")
	write(t, filepath.Join(tr.dir, "pb_hooks/safedir/data.db"), "// safe")
	symlink(t, "../pb_data/data.db", filepath.Join(hooks, "probe"))
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			os.Remove(target)
			os.Remove(dir)
			if i%2 == 0 {
				os.Symlink("../pb_data/data.db", target)
				os.Symlink("../pb_data", dir)
			} else {
				os.Link(filepath.Join(hooks, "safe.js"), target)
				os.Rename(filepath.Join(hooks, "safedir"), dir)
				os.Rename(dir, filepath.Join(hooks, "safedir"))
			}
		}
	}()
	reads := 0
	for range 1000 {
		for _, p := range []string{"pb_hooks/swap.js", "pb_hooks/swapdir/data.db"} {
			f, _, err := tr.openFile(p)
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(f)
			f.Close()
			if reads++; bytes.Contains(b, []byte(secret)) {
				t.Fatalf("%s led to the database", p)
			}
		}
	}
	close(stop)
	<-done
	t.Logf("%d reads got through", reads)
}

func TestLargeFolderComesInParts(t *testing.T) {
	tr := appFolder(t)
	const n = 2500
	dir := filepath.Join(tr.dir, "node_modules")
	for i := range n {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%05d.js", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var all []string
	after := ""
	for parts := 0; ; parts++ {
		l, err := tr.list("node_modules", after, 200)
		if err != nil {
			t.Fatal(err)
		}
		if l.Total != n+1 || len(l.Entries) > 200 {
			t.Fatalf("total %d, %d entries", l.Total, len(l.Entries))
		}
		all = append(all, names(l)...)
		if after = l.Next; after == "" {
			break
		}
		if parts > n {
			t.Fatal("it never ends")
		}
	}
	if len(all) != n+1 || all[0] != "left-pad" || !slices.IsSorted(all[1:]) || len(slices.Compact(slices.Clone(all))) != n+1 {
		t.Fatalf("%d names, first %s", len(all), all[0])
	}
	if _, err := tr.list("node_modules", "x/../y", 200); err == nil {
		t.Error("took a position that isn't one")
	}
}

func TestZIPLimits(t *testing.T) {
	tr := appFolder(t)
	files, size := maxZIPFiles, maxZIPBytes
	defer func() { maxZIPFiles, maxZIPBytes = files, size }()
	maxZIPFiles = 1
	if _, err := zipOf(t, tr, "pb_hooks"); !errors.Is(err, filesv1.ErrTooLarge) {
		t.Errorf("too many files: %v", err)
	}
	maxZIPFiles, maxZIPBytes = files, 10
	if _, err := zipOf(t, tr, "pb_hooks"); !errors.Is(err, filesv1.ErrTooLarge) {
		t.Errorf("too many bytes: %v", err)
	}
	// one file is sent as it is, whatever its size
	if s, err := tr.choose(context.Background(), []string{"logs/exec.log"}); err != nil || s.zip {
		t.Errorf("one large file: %+v %v", s, err)
	}
	// what grew since it was measured ends the ZIP too
	maxZIPBytes = 1 << 20
	s, err := tr.choose(context.Background(), []string{"pb_hooks"})
	if err != nil {
		t.Fatal(err)
	}
	maxZIPBytes = 10
	if err := tr.writeZIP(context.Background(), io.Discard, s); !errors.Is(err, errTooLarge) {
		t.Errorf("grown: %v", err)
	}
	maxZIPBytes = size
	if _, err := zipOf(t, tr, "pb_hooks/lib/deep", "nothing_here"); err == nil {
		t.Error("a path that isn't there")
	}
	if err := os.Mkdir(filepath.Join(tr.dir, "pb_empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := zipOf(t, tr, "pb_empty"); err == nil {
		t.Error("an empty folder")
	}
}

// The databases and .env stay closed under another name.
func TestHardLinks(t *testing.T) {
	tr := appFolder(t)
	for from, to := range map[string]string{"pb_data/data.db": "pb_public/a.db", ".env": "pb_public/b.txt", "pb_public/index.html": "pb_public/c.html"} {
		if err := os.Link(filepath.Join(tr.dir, from), filepath.Join(tr.dir, to)); err != nil {
			t.Skip(err)
		}
	}
	tr = mustTree(t, tr.dir, tr.data)
	for _, p := range []string{"pb_public/a.db", "pb_public/b.txt"} {
		if _, _, err := tr.openFile(p); !errors.Is(err, filesv1.ErrClosed) {
			t.Errorf("%s: %v", p, err)
		}
		if entryOf(t, mustList(t, tr, "pb_public"), filepath.Base(p)).Open {
			t.Errorf("%s is listed as open", p)
		}
	}
	got, err := zipOf(t, tr, "pb_public")
	if err != nil || len(got) != 2 || got["pb_public/c.html"] == "" { // a deploy hard-links the files it puts in place
		t.Errorf("%v %v", got, err)
	}
}

func TestWalkLimits(t *testing.T) {
	tr := appFolder(t)
	if err := os.MkdirAll(filepath.Join(tr.dir, "pb_deep"+strings.Repeat("/d", maxZIPDepth+5)), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.choose(context.Background(), []string{"pb_deep"}); !errors.Is(err, filesv1.ErrTooLarge) {
		t.Errorf("too deep: %v", err)
	}
	files := maxZIPFiles
	defer func() { maxZIPFiles = files }()
	maxZIPFiles = 3
	for i := range 5 {
		if err := os.MkdirAll(filepath.Join(tr.dir, "pb_wide", strconv.Itoa(i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tr.choose(context.Background(), []string{"pb_wide"}); !errors.Is(err, filesv1.ErrTooLarge) {
		t.Errorf("too many folders: %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := tr.choose(ctx, []string{"pb_hooks/main.pb.js", "pb_public/index.html"}); !errors.Is(err, context.Canceled) {
		t.Errorf("nobody waits for it: %v", err)
	}
}

func TestPositionKeepsEveryByte(t *testing.T) {
	for _, p := range []position{{true, "a/b"}, {false, "\xff\xfe"}, {false, "é"}} {
		if got, ok := parsePosition(p.String()); !ok || got != p {
			t.Errorf("%q: %q %v", p.name, got.name, ok)
		}
	}
}

func mustTree(t *testing.T, dir, data string) tree {
	t.Helper()
	tr, err := newTree(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// Without a list of what must stay closed, nothing opens.
func TestTreeThatCannotBeRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	write(t, file, "")
	if _, err := newTree(file, filepath.Join(file, "pb_data")); err == nil {
		t.Error("a folder that can't be listed")
	}
}
