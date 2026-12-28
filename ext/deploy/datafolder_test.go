package deploy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appWithDataFolder is an app whose data folder is beside its code and isn't called pb_data (--dir=pb_something):
// PocketBase's test app makes its data folder pb_test_<random> in the temp folder.
func appWithDataFolder(t *testing.T) (r *p1Remote, dir, name string) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	r = newP1RemoteWith(t, func(c *Config) { c.Dir = "" })
	dir, name = filepath.Split(r.app.DataDir())
	if !strings.HasPrefix(name, "pb_") {
		t.Skipf("the test app's data folder is %s", name)
	}
	return r, dir, name
}

func (r *p1Remote) call(t *testing.T, method, path string, body []byte) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, r.url+Prefix+path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+r.token(t, "_superusers", "test@example.com", ScopeDeploy))
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// No route of the API reaches the data folder, whatever it's called and however its name is spelled.
func TestDataFolderIsClosed(t *testing.T) {
	r, dir, name := appWithDataFolder(t)
	db := filepath.Join(r.app.DataDir(), "data.db")
	os.MkdirAll(filepath.Join(r.app.DataDir(), "storage"), 0o755)
	os.WriteFile(filepath.Join(r.app.DataDir(), "storage", "upload"), []byte("private"), 0o644)
	os.MkdirAll(filepath.Join(dir, "pb_data"), 0o755)
	os.WriteFile(filepath.Join(dir, "pb_data", "data.db"), []byte("SQLite format 3"), 0o644)
	os.MkdirAll(filepath.Join(dir, "pb_hooks"), 0o755)
	os.WriteFile(filepath.Join(dir, "pb_hooks", "main.pb.js"), []byte("//"), 0o644)
	hash := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

	for _, p := range []string{name, "pb_" + strings.ToUpper(name[3:]), "pb_data", "pb_Data", "pb_DATA"} {
		for _, f := range []string{"/data.db", "/storage/upload", "/storage", ""} {
			q := "?path=" + url.QueryEscape(p+f)
			if s, b := r.call(t, "GET", "/files/raw"+q, nil); s != 400 {
				t.Errorf("read %s%s: %d %.40q", p, f, s, b)
			}
			if s, b := r.call(t, "GET", "/files"+q+"&recursive=1", nil); s != 400 {
				t.Errorf("list %s%s: %d %.80q", p, f, s, b)
			}
			if s, b := r.call(t, "DELETE", "/files"+q+"&recursive=1", nil); s != 400 {
				t.Errorf("delete %s%s: %d %.80q", p, f, s, b)
			}
		}
		if s, b := r.call(t, "PUT", "/files/raw?final=1&path="+url.QueryEscape(p+"/new.txt"), []byte("x")); s != 400 {
			t.Errorf("write %s: %d %s", p, s, b)
		}
		files, _ := json.Marshal(map[string]any{"files": map[string]string{p + "/new.txt": hash("x")}, "partial": true})
		for _, route := range []string{"/check", "/commit"} {
			if s, b := r.call(t, "POST", route, files); s != 400 {
				t.Errorf("%s to %s: %d %s", route, p, s, b)
			}
		}
		paths, _ := json.Marshal(map[string]any{"paths": []string{p + "/data.db", p + "/storage/upload"}})
		_, b := r.call(t, "POST", "/files/bundle", paths)
		_, empty := r.call(t, "POST", "/files/bundle", []byte(`{"paths":[]}`))
		if b != empty {
			t.Errorf("bundle of %s: %d bytes, an empty one is %d", p, len(b), len(empty))
		}
	}
	for _, route := range []string{"/files?recursive=1", "/tree?deep=1"} {
		if s, b := r.call(t, "GET", route, nil); s != 200 || strings.Contains(b, name) || strings.Contains(b, "data.db") || !strings.Contains(b, "main.pb.js") {
			t.Errorf("%s: %d %.300s", route, s, b)
		}
	}
	if _, err := os.Stat(db); err != nil {
		t.Error(err)
	}
}

// A deploy removes the code files the project doesn't have. The data folder isn't one of them.
func TestDeployKeepsDataFolder(t *testing.T) {
	r, dir, name := appWithDataFolder(t)
	os.MkdirAll(filepath.Join(dir, "pb_hooks"), 0o755)
	os.WriteFile(filepath.Join(dir, "pb_hooks", "old.pb.js"), []byte("//"), 0o644)
	project := t.TempDir()
	os.MkdirAll(filepath.Join(project, "pb_hooks"), 0o755)
	os.WriteFile(filepath.Join(project, "pb_hooks", "main.pb.js"), []byte("// new"), 0o644)
	c := r.client(t, r.token(t, "_superusers", "test@example.com", ScopeDeploy, "remote", "remote:read"))
	res, err := Deploy(context.Background(), c, DeployOptions{CollectOptions: CollectOptions{Dir: project}})
	if err != nil {
		t.Fatal(err)
	}
	if res.WrittenCount != 1 || res.DeletedCount != 1 {
		t.Errorf("wrote %v, deleted %v", res.Written, res.Deleted)
	}
	if _, err := os.Stat(filepath.Join(r.app.DataDir(), "data.db")); err != nil {
		t.Errorf("the deploy removed the database in %s: %v", name, err)
	}
}

// The project's own data folder never ships either.
func TestCollectSkipsDataFolder(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"pb_prod/data.db", "pb_prod/auxiliary.db", "pb_prod/storage/x", "pb_hooks/main.pb.js", "pb_Data/data.db", "pb_custom/data.db"} {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(dir, f), []byte(f), 0o644)
	}
	set, err := Collect(CollectOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range set.Files {
		got = append(got, f.Path)
	}
	if strings.Join(got, " ") != "pb_custom/data.db pb_hooks/main.pb.js" {
		t.Errorf("collected %v", got)
	}
}
