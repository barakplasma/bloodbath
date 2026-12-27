package deploy

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// cacheOf lists a store's cached files as "uploads/<name>" and "blobs/<name>".
func cacheOf(root string) []string {
	out := []string{}
	for _, dir := range []string{"blobs", "uploads"} {
		for _, f := range cached(filepath.Join(root, dir)) {
			out = append(out, dir+"/"+f.name)
		}
	}
	slices.Sort(out)
	return out
}

func (f *apiFixture) cacheRoot(id string) string { return filepath.Join(f.root, "deploys", id) }
func (f *apiFixture) cache() []string            { return cacheOf(f.cacheRoot("inst1")) }

// age makes every cached file d older.
func age(t *testing.T, root string, d time.Duration) {
	t.Helper()
	for _, dir := range []string{"blobs", "uploads"} {
		for _, f := range cached(filepath.Join(root, dir)) {
			at := f.mtime.Add(-d)
			if err := os.Chtimes(f.path, at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (f *apiFixture) upload(content ...string) resp {
	var b [][]byte
	for _, c := range content {
		b = append(b, []byte(c))
	}
	return f.do("POST", Prefix+"/blobs", encodeBundle(b...))
}

func (f *apiFixture) commit(content map[string]string) resp {
	m, _ := files(content)
	return f.do("POST", Prefix+"/commit", map[string]any{"files": m})
}

func (f *apiFixture) waitCache(want []string) {
	f.t.Helper()
	for range 500 {
		if reflect.DeepEqual(f.cache(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("cache: %v, want %v", f.cache(), want)
}

// fakeDisk is a disk of a set size, whose free space shrinks by what the deploy caches hold.
type fakeDisk struct {
	mu          sync.Mutex
	free, total int64
}

func (d *fakeDisk) set(free int64) { d.mu.Lock(); d.free = free; d.mu.Unlock() }

func (d *fakeDisk) usage(string) (int64, int64, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.free, d.total, true
}

func TestCacheKeepsOnlyReplacedContentWithinTheLimit(t *testing.T) {
	f := newAPIFixture(t)
	f.api.limits.blobBytes = 10
	version := func(c string) map[string]string { return map[string]string{"pb_public/a": c} }
	for _, step := range []struct {
		content string
		want    []string
	}{
		{"1111", nil},
		{"2222", []string{"1111"}},
		{"3333", []string{"1111", "2222"}},
		{"4444", []string{"2222", "3333"}}, // 1111, the oldest, dropped
		{"2222", []string{"3333", "4444"}}, // back to a kept version: not kept twice
		{"a file over the limit", []string{"4444", "2222"}},
		{"5555", []string{"4444", "2222"}}, // the big file isn't kept
	} {
		if r := f.deploy(version(step.content), nil); r.status != 200 {
			t.Fatalf("%s: %d %s", step.content, r.status, r.raw)
		}
		if f.read("pb_public/a") != step.content {
			t.Fatalf("deployed %q, want %q", f.read("pb_public/a"), step.content)
		}
		want := []string{}
		for _, c := range step.want {
			want = append(want, "blobs/"+sha(c))
		}
		slices.Sort(want)
		if got := f.cache(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: cache %v, want %v", step.content, got, want)
		}
	}
}

func TestCacheGoingBackUploadsNothing(t *testing.T) {
	f := newAPIFixture(t)
	v1, v2 := map[string]string{"pb_public/a": "one"}, map[string]string{"pb_public/a": "two"}
	f.deploy(v1, nil)
	f.deploy(v2, nil)
	m, _ := files(v1)
	if r := f.do("POST", Prefix+"/check", map[string]any{"files": m}); len(r.body["missing"].([]any)) != 0 {
		t.Fatalf("%s", r.raw)
	}
	if r := f.commit(v1); r.status != 200 || f.read("pb_public/a") != "one" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

// Caches of earlier versions held a copy of every deployed file and the manifests.
func TestCacheFromEarlierVersion(t *testing.T) {
	f := newAPIFixture(t)
	f.put("pb_public/a", "deployed")
	root := f.cacheRoot("inst1")
	for _, c := range []string{"deployed", "older"} {
		p := blobPath(filepath.Join(root, "blobs"), sha(c))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(c), 0o644)
	}
	_ = os.MkdirAll(filepath.Join(root, "manifests"), 0o755)
	r := f.deploy(map[string]string{"pb_public/a": "deployed"}, nil)
	if r.body["nothingChanged"] != true {
		t.Fatalf("%s", r.raw)
	}
	if got := f.cache(); !reflect.DeepEqual(got, []string{"blobs/" + sha("older")}) {
		t.Fatalf("cache: %v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "manifests")); err == nil {
		t.Fatal("manifests left")
	}
}

func TestFailedDeployKeepsUploadsForARetryThenClearsThem(t *testing.T) {
	for _, name := range []string{"first deploy", "later deploy"} {
		t.Run(name, func(t *testing.T) {
			f := newAPIFixture(t)
			kept := []string{}
			if name == "later deploy" {
				f.deploy(map[string]string{"pb_public/a": "v0"}, nil)
				f.deploy(map[string]string{"pb_public/a": "v1"}, nil)
				kept = append(kept, "blobs/"+sha("v0"))
			}
			f.put("pb_public/blocker/node_modules/x.js", "in the way")
			content := map[string]string{"pb_public/a": "v2", "pb_public/blocker": "X"}
			if r := f.deploy(content, nil); r.status != 409 {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			uploads := append(slices.Clone(kept), "uploads/"+sha("v2"), "uploads/"+sha("X"))
			slices.Sort(uploads)
			if got := f.cache(); !reflect.DeepEqual(got, uploads) {
				t.Fatalf("after the failure: %v, want %v", got, uploads)
			}

			// a retry finds them
			m, _ := files(content)
			if r := f.do("POST", Prefix+"/check", map[string]any{"files": m}); len(r.body["missing"].([]any)) != 0 {
				t.Fatalf("retry would upload again: %s", r.raw)
			}
			// no retry: gone after the wait
			age(t, f.cacheRoot("inst1"), time.Hour)
			if err := f.api.Sweep(context.Background(), "inst1"); err != nil {
				t.Fatal(err)
			}
			if got := f.cache(); !reflect.DeepEqual(got, kept) {
				t.Fatalf("after the wait: %v, want %v", got, kept)
			}

			// and the deploy still works once the cause is gone
			_ = os.RemoveAll(f.instFile("pb_public/blocker"))
			if r := f.deploy(content, nil); r.status != 200 || f.read("pb_public/blocker") != "X" {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			if slices.ContainsFunc(f.cache(), func(s string) bool { return strings.HasPrefix(s, "uploads/") }) {
				t.Fatalf("uploads left after the deploy: %v", f.cache())
			}
		})
	}
}

// Uploads nobody commits go by themselves, with no further request.
func TestAbandonedUploadIsClearedByTheTimer(t *testing.T) {
	f := newAPIFixture(t)
	f.api.limits.uploadIdle = 200 * time.Millisecond
	if r := f.upload("never committed"); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	f.waitCache([]string{})
}

// One recent upload keeps the older ones of a long upload.
func TestUploadInProgressIsKept(t *testing.T) {
	f := newAPIFixture(t)
	f.upload("first bundle")
	age(t, f.cacheRoot("inst1"), time.Hour)
	f.upload("second bundle")
	if err := f.api.Sweep(context.Background(), "inst1"); err != nil {
		t.Fatal(err)
	}
	if got := f.cache(); len(got) != 2 {
		t.Fatalf("an upload in progress lost files: %v", got)
	}
	if r := f.commit(map[string]string{"pb_public/1": "first bundle", "pb_public/2": "second bundle"}); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if got := f.cache(); len(got) != 0 {
		t.Fatalf("cache: %v", got)
	}
}

func TestSweepWaitsForTheInstanceLock(t *testing.T) {
	f := newAPIFixture(t)
	f.upload("x")
	age(t, f.cacheRoot("inst1"), time.Hour)
	fs, _ := f.api.opts.Files().Instance(context.Background(), "inst1")
	unlock, _ := fs.Lock(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.api.Sweep(context.Background(), "inst1") }()
	time.Sleep(50 * time.Millisecond)
	if len(f.cache()) != 1 {
		t.Fatal("swept while a deploy held the lock")
	}
	unlock()
	if err := <-done; err != nil || len(f.cache()) != 0 {
		t.Fatal(err, f.cache())
	}
}

// Two deployed files never share an inode with each other or with the cache.
func TestDeployedFilesAreSeparate(t *testing.T) {
	f := newAPIFixture(t)
	if r := f.deploy(map[string]string{"pb_public/a": "same", "pb_public/b": "same"}, nil); r.status != 200 {
		t.Fatalf("%s", r.raw)
	}
	a, _ := os.Stat(f.instFile("pb_public/a"))
	b, _ := os.Stat(f.instFile("pb_public/b"))
	if os.SameFile(a, b) {
		t.Fatal("two deployed files are one inode")
	}
	if got := f.cache(); len(got) != 0 {
		t.Fatalf("the cache still links to a deployed file: %v", got)
	}
}

// A damaged blob is asked for again instead of failing every deploy.
func TestDamagedBlobIsUploadedAgain(t *testing.T) {
	f := newAPIFixture(t)
	f.upload("good")
	_ = os.WriteFile(blobPath(filepath.Join(f.cacheRoot("inst1"), "uploads"), sha("good")), []byte("bad"), 0o644)
	content := map[string]string{"pb_public/a": "good"}
	if r := f.commit(content); r.status != 409 || len(r.body["missing"].([]any)) != 1 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if r := f.deploy(content, nil); r.status != 200 || f.read("pb_public/a") != "good" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

const mb = 1 << 20

func TestUploadRefusedWithoutSpace(t *testing.T) {
	f := newAPIFixture(t)
	disk := &fakeDisk{free: 600 * mb, total: 100_000 * mb}
	f.api.space.usage = disk.usage
	f.deploy(map[string]string{"pb_public/a": "v1"}, nil)
	f.deploy(map[string]string{"pb_public/a": "v2"}, nil)

	// the whole deploy counts, not only this bundle
	r := f.do("POST", Prefix+"/blobs?remaining=209715200", encodeBundle([]byte("v3")))
	if r.status != http.StatusInsufficientStorage || num0(r.body["needed"]) != 200*mb || num0(r.body["free"]) != 600*mb || num0(r.body["keepFree"]) != 512*mb {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if msg := r.body["message"].(string); !strings.Contains(msg, "needs 209.7 MB, and 629.1 MB is free, of which 536.9 MB must stay free") {
		t.Fatal(msg)
	}
	if got := f.cache(); len(got) != 0 { // its replaced files were dropped to make room; nothing was stored
		t.Fatalf("cache: %v", got)
	}
	if f.read("pb_public/a") != "v2" {
		t.Fatal("the app changed")
	}
	// a client that doesn't say, on a disk already below the limit
	disk.set(100 * mb)
	if r := f.upload("v3"); r.status != http.StatusInsufficientStorage {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	disk.set(600 * mb)
	if r := f.deploy(map[string]string{"pb_public/a": "v3"}, nil); r.status != 200 {
		t.Fatalf("with space again: %d %s", r.status, r.raw)
	}
}

func TestCommitRefusedWithoutSpace(t *testing.T) {
	f := newAPIFixture(t)
	disk := &fakeDisk{free: 600 * mb, total: 100_000 * mb}
	f.api.space.usage = disk.usage
	f.put("pb_public/a", "A")
	disk.set(10 * mb)
	// copying a file already on disk needs space
	r := f.commit(map[string]string{"pb_public/a": "A", "pb_public/b": "A"})
	if r.status != http.StatusInsufficientStorage || num0(r.body["needed"]) != 1 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if _, err := os.Stat(f.instFile("pb_public/b")); err == nil || f.read("pb_public/a") != "A" {
		t.Fatal("the app changed")
	}
	if left, _ := os.ReadDir(filepath.Join(f.cacheRoot("inst1"), "tmp")); len(left) != 0 {
		t.Fatalf("staging left: %v", left)
	}
	// a deploy that writes nothing new isn't refused: deleting files works on a full disk
	if r := f.commit(map[string]string{}); r.status != 200 || f.read("pb_public/a") != "" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

func TestKeepFree(t *testing.T) {
	for total, want := range map[int64]int64{1000 * mb: 50 * mb, 10_000 * mb: 500 * mb, 100_000 * mb: 512 * mb} {
		if got := keepFree(total); got != want {
			t.Errorf("keepFree(%d MB) = %d MB, want %d", total/mb, got/mb, want/mb)
		}
	}
	d := newDiskSpace()
	d.usage = func(string) (int64, int64, bool) { return 0, 0, false }
	if _, err := d.reserve(t.TempDir(), 1<<40, 1<<40); err != nil {
		t.Fatalf("free space unknown: %v", err)
	}
	if free, total, ok := diskUsage(t.TempDir()); !ok || free <= 0 || total < free {
		t.Fatalf("diskUsage: %d %d %v", free, total, ok)
	}
}

// Deploys writing at the same time count each other's unwritten bytes.
func TestReservationsAdd(t *testing.T) {
	d := newDiskSpace()
	d.usage = func(string) (int64, int64, bool) { return 612 * mb, 100_000 * mb, true }
	dir := filepath.Join(t.TempDir(), "not", "there", "yet")
	done, err := d.reserve(dir, 60*mb, 60*mb)
	if err != nil {
		t.Fatal(err)
	}
	var ns *NoSpaceError
	if _, err := d.reserve(dir, 60*mb, 60*mb); !errors.As(err, &ns) || ns.Free != 552*mb {
		t.Fatalf("second deploy: %v", err)
	}
	done(60 * mb)
	if _, err := d.reserve(dir, 60*mb, 60*mb); err != nil {
		t.Fatal(err)
	}
}

func TestTwoAppsDeployAtOnce(t *testing.T) {
	f := newAPIFixture(t)
	f.be.insts["other.example.com"] = Instance{ID: "inst2", Subdomain: "other", OwnerID: "user1", Power: true}
	f.mgr.dirs["inst2"] = filepath.Join(f.root, "instances", "inst2")
	disk := &fakeDisk{free: 600 * mb, total: 100_000 * mb}
	f.api.space.usage = disk.usage
	post := func(host, path string, body any) resp { return f.do("POST", Prefix+path, body, withHost(host)) }
	var wg sync.WaitGroup
	for _, host := range []string{"myapp.example.com", "other.example.com"} {
		wg.Go(func() {
			for i := range 15 {
				c := host + strings.Repeat("x", i)
				if r := post(host, "/blobs", encodeBundle([]byte(c), []byte("shared"))); r.status != 200 {
					t.Errorf("%s upload: %d %s", host, r.status, r.raw)
				}
				body := map[string]any{"files": map[string]string{"pb_public/a": sha(c), "pb_public/s": sha("shared")}}
				if r := post(host, "/commit", body); r.status != 200 {
					t.Errorf("%s commit: %d %s", host, r.status, r.raw)
				}
			}
		})
	}
	wg.Wait()
	for id, host := range map[string]string{"inst1": "myapp.example.com", "inst2": "other.example.com"} {
		b, _ := os.ReadFile(filepath.Join(f.root, "instances", id, "pb_public", "a"))
		if string(b) != host+strings.Repeat("x", 14) {
			t.Errorf("%s has %q", id, b)
		}
		if got := cacheOf(f.cacheRoot(id)); len(got) != 14 {
			t.Errorf("%s cache: %v", id, got)
		}
	}
	if f.api.space.pending != 0 {
		t.Errorf("%d bytes still reserved", f.api.space.pending)
	}
}

// The CLI sends the size of the whole upload, stops at the refusal and prints the server's reason.
func TestClientShowsNoSpace(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		(&API{log: slog.New(slog.DiscardHandler)}).fail(w, &NoSpaceError{Needed: 3 * mb, Free: 2 * mb, KeepFree: mb})
	}))
	defer srv.Close()
	dir := t.TempDir()
	byHash := map[string]LocalFile{}
	var hashes []string
	for _, c := range []string{"aaaa", "bbbb"} {
		p := filepath.Join(dir, c)
		_ = os.WriteFile(p, []byte(c), 0o644)
		byHash[sha(c)] = LocalFile{Path: c, Hash: sha(c), Size: 4, Source: p}
		hashes = append(hashes, sha(c))
	}
	defer func(n int64) { UploadBatchBytes = n }(UploadBatchBytes)
	UploadBatchBytes = 4
	c := &Client{Client: &remoteclient.Client{Remote: &remoteclient.Remote{URL: srv.URL}}, Prefix: Prefix}
	err := (&uploader{c: c, byHash: byHash, log: func(string) {}}).send(context.Background(), hashes)
	if err == nil || !strings.HasPrefix(err.Error(), "Not enough disk space on the server: this deploy needs 3.1 MB, and 2.1 MB is free") {
		t.Fatalf("%v", err)
	}
	if len(asked) != 1 || !strings.HasSuffix(asked[0], "/blobs?remaining=8") {
		t.Fatalf("requests: %v", asked)
	}
}

// An app that starts clears uploads abandoned before it stopped.
func TestAppSweepsAtStart(t *testing.T) {
	root := t.TempDir()
	p := blobPath(filepath.Join(root, "uploads"), sha("abandoned"))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte("abandoned"), 0o644)
	age(t, root, time.Hour)
	newP1RemoteWith(t, func(cfg *Config) { cfg.StoreDir = root })
	for range 500 {
		if len(cacheOf(root)) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("not swept: %v", cacheOf(root))
}
