package deploy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// Data folders in unusual places, and projects that have one of their own. Each test puts a database where a deploy,
// a file API call or a sync could reach it, and checks it's still there.

type oneFolder struct{ l *fsv1.Local }

func (f oneFolder) Instance(context.Context, string) (fsv1.FS, error) { return f.l, nil }

type folderBackend struct{}

func (folderBackend) Lookup(*http.Request) (Instance, bool) {
	return Instance{ID: "i", Power: true}, true
}
func (folderBackend) Authenticate(*http.Request, Instance) (Auth, error) {
	return Auth{UserID: "u", Scopes: ReadWrite, Via: "jwt"}, nil
}

type folderAPI struct {
	t   *testing.T
	url string
}

func hashText(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func putFile(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
func fileText(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "ERR " + err.Error()
	}
	return string(b)
}
func newFolderAPI(t *testing.T, dir, data string) *folderAPI {
	cache := t.TempDir()
	l := &fsv1.Local{Folder: func() string { return dir }, Data: func() string { return data }, Cache: func(string) string { return cache }}
	api := New(Options{Prefix: Prefix, Backend: folderBackend{}, Files: func() fsv1.Files { return oneFolder{l} }})
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	return &folderAPI{t, srv.URL}
}
func (p *folderAPI) call(method, path string, body []byte) (int, string) {
	req, _ := http.NewRequest(method, p.url+Prefix+path, bytes.NewReader(body))
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}
func (p *folderAPI) client() *Client {
	return &Client{Client: &remoteclient.Client{Remote: &remoteclient.Remote{Name: "d", URL: p.url}, HTTP: &http.Client{Transport: &http.Transport{}}}, Prefix: Prefix}
}
func (p *folderAPI) commit(files map[string]string, extra map[string]any) (int, string) {
	var bs [][]byte
	m := map[string]string{}
	for k, v := range files {
		m[k] = hashText(v)
		bs = append(bs, []byte(v))
	}
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(EncodeBundle(bs))
	w.Close()
	p.call("POST", "/blobs", gz.Bytes())
	b := map[string]any{"files": m}
	for k, v := range extra {
		b[k] = v
	}
	j, _ := json.Marshal(b)
	return p.call("POST", "/commit", j)
}

func wantText(t *testing.T, p, want string) {
	t.Helper()
	if got := fileText(p); got != want {
		t.Errorf("%s: got %q, want %q", p, got, want)
	}
}

func symlink(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skip(err)
	}
}

func (p *folderAPI) syncer(dir string) *Syncer {
	s, err := NewSyncer(p.client(), SyncOptions{CollectOptions: CollectOptions{Dir: dir}, Log: func(m string) { p.t.Log(m) }})
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func TestDeleteAboveDataFolder(t *testing.T) {
	t.Run("link", func(t *testing.T) {
		dir := t.TempDir()
		db := filepath.Join(dir, "pb_store/vol/data/data.db")
		putFile(t, db, "DB")
		symlink(t, filepath.Join(dir, "pb_store/vol/data"), filepath.Join(dir, "pb_data"))
		p := newFolderAPI(t, dir, filepath.Join(dir, "pb_data"))
		for _, at := range []string{"pb_store/vol/data", "pb_store/vol", "pb_store"} {
			if s, b := p.call("DELETE", "/files?recursive=1&path="+at, nil); s != 400 {
				t.Errorf("%s: %d %s", at, s, b)
			}
		}
		wantText(t, db, "DB")
	})
	t.Run("relative", func(t *testing.T) {
		dir := t.TempDir()
		cwd := filepath.Join(dir, "pb_a/b/c")
		putFile(t, filepath.Join(cwd, "data/data.db"), "DB")
		t.Chdir(cwd)
		p := newFolderAPI(t, dir, "data")
		if s, b := p.call("DELETE", "/files?recursive=1&path=pb_a/b", nil); s != 400 {
			t.Errorf("%d %s", s, b)
		}
		wantText(t, filepath.Join(cwd, "data/data.db"), "DB")
	})
}

func TestDataFolderInNodeModules(t *testing.T) {
	for _, d := range []string{"node_modules", "node_modules/data"} {
		dir := t.TempDir()
		db := filepath.Join(dir, d, "data.db")
		putFile(t, db, "DB")
		p := newFolderAPI(t, dir, filepath.Join(dir, d))
		if s, b := p.commit(map[string]string{d + "/data.db": "NEW"}, map[string]any{"partial": true}); s != 400 {
			t.Errorf("%s: %d %s", d, s, b)
		}
		wantText(t, db, "DB")
	}
	// a link in node_modules makes a deploy replace the whole folder
	dir := t.TempDir()
	db := filepath.Join(dir, "node_modules/data/data.db")
	putFile(t, db, "DB")
	symlink(t, "/nowhere", filepath.Join(dir, "node_modules/x"))
	p := newFolderAPI(t, dir, filepath.Join(dir, "node_modules/data"))
	if s, b := p.commit(map[string]string{"node_modules/p/i.js": "1"}, nil); s != 409 {
		t.Errorf("replace: %d %s", s, b)
	}
	wantText(t, db, "DB")
}

func TestDataFolderLayouts(t *testing.T) {
	for _, c := range []struct {
		data  string
		reach []string
	}{
		{"pb_x/y/data", []string{"pb_x/y/data", "pb_x/Y/DATA", "pb_X/y/data"}},
		{"pb_hooks", []string{"pb_hooks", "pb_Hooks"}},
		{"patches", []string{"patches"}},
		{"node_modules", []string{"node_modules"}},
	} {
		dir := t.TempDir()
		db := filepath.Join(dir, c.data, "data.db")
		putFile(t, db, "DB")
		putFile(t, filepath.Join(dir, "package.json"), "{}")
		p := newFolderAPI(t, dir, filepath.Join(dir, c.data))
		for _, r := range c.reach {
			q := url.QueryEscape(r + "/data.db")
			// 404 or 200 on a disk where the other spelling is another folder: the database stays either way
			if s, b := p.call("GET", "/files/raw?path="+q, nil); s == 200 {
				t.Errorf("%s: read %s", r, b)
			}
			p.call("PUT", "/files/raw?final=1&path="+q, []byte("NEW"))
			p.call("DELETE", "/files?path="+q, nil)
			p.commit(map[string]string{r + "/data.db": "NEW"}, map[string]any{"partial": true})
			wantText(t, db, "DB")
		}
		if s, b := p.commit(map[string]string{"package.json": "{}"}, nil); s != 200 {
			t.Errorf("%s: full deploy %d %s", c.data, s, b)
		}
		wantText(t, db, "DB")
	}
}

// A data folder that can't be looked at stops the API: an empty listing would make dev delete the project's files.
func TestUnreadableDataFolder(t *testing.T) {
	srv, loc, vol := t.TempDir(), t.TempDir(), t.TempDir()
	putFile(t, filepath.Join(srv, "pb_hooks/a.js"), "1")
	putFile(t, filepath.Join(loc, "pb_hooks/a.js"), "1")
	putFile(t, filepath.Join(vol, "d/data/data.db"), "DB")
	p := newFolderAPI(t, srv, filepath.Join(vol, "d/data"))
	s := p.syncer(loc)
	if err := s.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(vol, "d"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(vol, "d"), 0o755)
	if _, err := os.Stat(filepath.Join(vol, "d/data")); err == nil || os.IsNotExist(err) {
		t.Skip("this user can read every folder")
	}
	if st, b := p.call("GET", "/tree?deep=1", nil); st != 503 {
		t.Errorf("tree: %d %s", st, b)
	}
	if err := s.Sync(context.Background()); err == nil {
		t.Error("the sync went on")
	}
	wantText(t, filepath.Join(loc, "pb_hooks/a.js"), "1")
}

func TestUploadDoesNotFollowLinks(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	putFile(t, filepath.Join(out, "x"), "OUT")
	putFile(t, filepath.Join(dir, "pb_hooks/z"), "1")
	symlink(t, filepath.Join(out, "x"), filepath.Join(dir, "pb_hooks/a.js"+uploadSuffix))
	p := newFolderAPI(t, dir, filepath.Join(dir, "pb_data"))
	for _, q := range []string{"", "&offset=3&final=1", "&final=1"} {
		if s, b := p.call("PUT", "/files/raw?path=pb_hooks/a.js"+q, []byte("NEW")); s != 409 {
			t.Errorf("%q: %d %s", q, s, b)
		}
	}
	wantText(t, filepath.Join(out, "x"), "OUT")
	// a hard link: writing the rest of an upload would write to the other name
	if err := os.Link(filepath.Join(out, "x"), filepath.Join(dir, "pb_hooks/b.js"+uploadSuffix)); err == nil && runtime.GOOS != "windows" {
		if s, b := p.call("PUT", "/files/raw?path=pb_hooks/b.js&offset=3", []byte("NEW")); s != 409 {
			t.Errorf("hard link: %d %s", s, b)
		}
		wantText(t, filepath.Join(out, "x"), "OUT")
	}
	if s, b := p.call("PUT", "/files/raw?final=1&path=pb_hooks/z/under", []byte("NEW")); s != 409 {
		t.Errorf("below a file: %d %s", s, b)
	}
	// an ordinary upload in two parts still works, and so does starting over
	for _, c := range []struct{ q, body string }{{"", "old"}, {"", "ab"}, {"&offset=2&final=1", "cd"}} {
		if s, b := p.call("PUT", "/files/raw?path=pb_new/f.txt"+c.q, []byte(c.body)); s != 200 {
			t.Fatalf("%q: %d %s", c.q, s, b)
		}
	}
	wantText(t, filepath.Join(dir, "pb_new/f.txt"), "abcd")
}

// The project's own data folder, against a server that lists a folder of that name as code.
func TestClientKeepsLocalData(t *testing.T) {
	setup := func(t *testing.T) (p *folderAPI, srv, loc string) {
		srv, loc = t.TempDir(), t.TempDir()
		putFile(t, filepath.Join(srv, "pb_prod/data.db"), "SERVER")
		putFile(t, filepath.Join(srv, "pb_prod/data.db-wal"), "SERVER")
		putFile(t, filepath.Join(srv, "pb_hooks/a.js"), "1")
		putFile(t, filepath.Join(loc, "pb_hooks/a.js"), "1")
		putFile(t, filepath.Join(loc, "pb_prod/data.db"), "LOCAL")
		putFile(t, filepath.Join(loc, "pb_prod/auxiliary.db"), "x")
		return newFolderAPI(t, srv, filepath.Join(srv, "pb_data")), srv, loc
	}
	check := func(t *testing.T, srv, loc string) {
		t.Helper()
		wantText(t, filepath.Join(loc, "pb_prod/data.db"), "LOCAL")
		wantText(t, filepath.Join(srv, "pb_prod/data.db"), "SERVER")
		if _, err := os.Lstat(filepath.Join(loc, "pb_prod/data.db-wal")); err == nil {
			t.Error("a file was added to the local data folder")
		}
	}
	t.Run("dev", func(t *testing.T) {
		p, srv, loc := setup(t)
		if err := p.syncer(loc).Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		check(t, srv, loc)
	})
	t.Run("dev after an earlier version synced it", func(t *testing.T) {
		p, srv, loc := setup(t)
		j, _ := json.Marshal(syncState{Remote: p.url, Files: map[string]string{
			"pb_prod/data.db": hashText("SERVER"), "pb_hooks/a.js": hashText("1")}})
		putFile(t, filepath.Join(loc, ".pocketone/sync.json"), string(j))
		if err := p.syncer(loc).Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		check(t, srv, loc)
	})
	t.Run("pull", func(t *testing.T) {
		p, srv, loc := setup(t)
		for _, o := range []PullOptions{
			{Paths: []string{"pb_prod"}, Force: true}, {Paths: []string{"pb_prod/data.db-wal"}}, {Force: true},
		} {
			o.Dir = loc
			if _, err := Pull(context.Background(), p.client(), o); (err != nil) != (o.Paths != nil) {
				t.Errorf("pull %v: %v", o.Paths, err)
			}
		}
		check(t, srv, loc)
	})
}

func TestCollectSkipsNestedData(t *testing.T) {
	loc := t.TempDir()
	putFile(t, filepath.Join(loc, "pb_local/data/data.db"), "DB")
	putFile(t, filepath.Join(loc, "pb_local/data/auxiliary.db"), "x")
	putFile(t, filepath.Join(loc, "pb_local/a.js"), "1")
	putFile(t, filepath.Join(loc, "pb_linked/auxiliary.db"), "x")
	putFile(t, filepath.Join(loc, "pb_linked/storage/private"), "x")
	symlink(t, filepath.Join(loc, "pb_local/data/data.db"), filepath.Join(loc, "pb_linked/data.db"))
	set, err := Collect(CollectOptions{Dir: loc})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range set.Files {
		got = append(got, f.Path)
	}
	if strings.Join(got, " ") != "pb_local/a.js" {
		t.Errorf("collected %v", got)
	}
}

// A server from before this rule lists its data folder as code, and a deploy without that folder would delete it.
func TestDeployStopsAtListedDataFolder(t *testing.T) {
	var after atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/tree") {
			after.Add(1)
			writeJSON(w, 200, map[string]any{"missing": []string{}})
			return
		}
		file := func(name string) TreeEntry { return TreeEntry{Name: name, Hash: hashText(name), Size: 1} }
		writeJSON(w, 200, TreeNode{Hash: "r", Exists: true, Entries: []TreeEntry{{Name: "pb_prod", Dir: true, Hash: "p"}},
			Folders: []TreeNode{{Path: "pb_prod", Hash: "p", Exists: true, Entries: []TreeEntry{file("auxiliary.db"), file("data.db")}}}})
	}))
	defer srv.Close()
	p := &folderAPI{t, srv.URL}
	for _, force := range []bool{false, true} {
		for _, base := range []bool{false, true} {
			loc := t.TempDir()
			putFile(t, filepath.Join(loc, "pb_hooks/a.js"), "1")
			if base {
				j, _ := json.Marshal(syncState{Remote: srv.URL, Files: map[string]string{"pb_hooks/a.js": hashText("1")}})
				putFile(t, filepath.Join(loc, ".pocketone/sync.json"), string(j))
			}
			_, err := Deploy(context.Background(), p.client(), DeployOptions{CollectOptions: CollectOptions{Dir: loc}, Force: force})
			var de *RemoteDataError
			if !errors.As(err, &de) {
				t.Errorf("force %v, base %v: %v", force, base, err)
			}
		}
	}
	if n := after.Load(); n != 0 {
		t.Errorf("%d requests after the check", n)
	}
}

func TestLinkedPackageData(t *testing.T) {
	loc, srv := t.TempDir(), t.TempDir()
	putFile(t, filepath.Join(loc, "package.json"), `{"dependencies":{"app":"*"}}`)
	putFile(t, filepath.Join(loc, "packages/app/package.json"), `{"name":"app","version":"1.0.0"}`)
	putFile(t, filepath.Join(loc, "packages/app/pb_data/data.db"), "DB")
	putFile(t, filepath.Join(loc, "packages/app/pb_data/auxiliary.db"), "x")
	if err := os.MkdirAll(filepath.Join(loc, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, "../packages/app", filepath.Join(loc, "node_modules/app"))
	// an earlier version sent it
	putFile(t, filepath.Join(srv, "node_modules/app/pb_data/data.db"), "DB")
	putFile(t, filepath.Join(srv, "node_modules/app/pb_data/auxiliary.db"), "x")
	p := newFolderAPI(t, srv, filepath.Join(srv, "pb_data"))
	if _, err := Deploy(context.Background(), p.client(), DeployOptions{CollectOptions: CollectOptions{Dir: loc}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(srv, "node_modules/app/pb_data/data.db")); err == nil {
		t.Error("the package's data folder is still on the server")
	}
	if _, err := os.Stat(filepath.Join(srv, "node_modules/app/package.json")); err != nil {
		t.Error(err)
	}
	// an installed package that ships both files deploys
	for _, v := range []string{"1", "2"} {
		if s, b := p.commit(map[string]string{"node_modules/q/fix/data.db": v, "node_modules/q/fix/auxiliary.db": "x"}, nil); s != 200 {
			t.Errorf("%s: %d %s", v, s, b)
		}
	}
}

// The same check on a server without /tree, and what a deploy says when it can't check.
func TestDeployChecksServerWithoutTree(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string // in pb_prod
		list  int      // the file listing's status
		want  string   // in the error; "" when the deploy goes on
	}{
		{"data folder", []string{"data.db", "auxiliary.db"}, 200, "Upgrade the server first"},
		{"code", []string{"data.db"}, 200, ""},
		{"no file API", nil, 404, ""},
		{"failing", nil, 500, "couldn't check the files"},
	} {
		var checked atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/tree"):
				writeJSON(w, 404, map[string]any{"message": "not found"})
			case strings.HasSuffix(r.URL.Path, "/files"):
				entries := []FileEntry{{Path: "pb_prod", IsDirectory: true}, {Path: "package.json"}}
				if r.URL.Query().Get("path") == "pb_prod" {
					entries = nil
					for _, f := range c.files {
						entries = append(entries, FileEntry{Path: "pb_prod/" + f})
					}
				}
				writeJSON(w, c.list, map[string]any{"entries": entries})
			default:
				checked.Store(true)
				writeJSON(w, 418, map[string]any{"message": "went on"})
			}
		}))
		loc := t.TempDir()
		putFile(t, filepath.Join(loc, "pb_hooks/a.js"), "1")
		p := &folderAPI{t, srv.URL}
		_, err := Deploy(context.Background(), p.client(), DeployOptions{CollectOptions: CollectOptions{Dir: loc}, Force: true})
		if err == nil || !strings.Contains(err.Error(), orStr(c.want, "went on")) || checked.Load() != (c.want == "") {
			t.Errorf("%s: %v", c.name, err)
		}
		srv.Close()
	}
}
