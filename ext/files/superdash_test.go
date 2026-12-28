package files_test

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/files"
	"pocketone.dev/ext/superdash/superdashtest"
)

const page = "/_/files/"

// folder says which folder is the app's: the test app's own is one all tests share.
type folder struct {
	fsv1.FS
	dir string
}

func (folder) Name() string { return "folder" }
func (f folder) Register(app core.App, _ extkit.Config) error {
	fsv1.Contract.Provide(app, f)
	return nil
}
func (f folder) Instance(context.Context, string) (fsv1.FS, error) { return f, nil }
func (f folder) Dir(context.Context) (string, error)               { return f.dir, nil }

func TestSuperdash(t *testing.T) {
	dir, code := t.TempDir(), "pb_hooks"
	s := superdashtest.New(t, nil, folder{dir: dir}, files.New())
	write(t, filepath.Join(dir, code, "main.js"), "// <b>hi</b>")
	write(t, filepath.Join(dir, code, ".env"), secret)
	write(t, filepath.Join(dir, code, "logo.png"), "\x00\x01")
	write(t, filepath.Join(dir, code, "empty.js"), "")

	super := s.SignedIn(devusers.SuperuserEmail)
	at := func(sub, path string) string { return page + sub + "?path=" + url.QueryEscape(path) }

	s.Page(page, super, 200, []string{code, filepath.Base(s.App.DataDir())}, nil)
	s.Page(at("", code), super, 200, []string{"main.js", ".env", "Download folder", "12 B"}, []string{`value="` + code + `/.env"`, `path=` + url.QueryEscape(code+"/.env")})
	s.Page(at("", filepath.Base(s.App.DataDir())), super, 200, []string{"data.db", "be opened or downloaded"}, []string{"Download folder", "download?path"})
	s.Page(at("view", code+"/main.js"), super, 200, []string{"// &lt;b&gt;hi&lt;/b&gt;"}, []string{"<b>hi</b>"})
	s.Page(at("view", code+"/logo.png"), super, 200, []string{"a text file"}, nil)
	s.Page(at("view", code+"/empty.js"), super, 200, []string{"The file is empty."}, nil)
	for _, p := range []string{code + "/.env", filepath.Base(s.App.DataDir()) + "/data.db", "../x"} {
		s.Page(at("view", p), super, 403, nil, []string{secret})
		if res := s.Do("GET", at("download", p), nil, super); res.StatusCode != 403 {
			t.Errorf("download %s: %d", p, res.StatusCode)
		}
	}
	s.Page(at("", "nothing"), super, 404, nil, nil)

	for _, res := range []struct {
		status int
		url    string
		text   string
	}{
		{303, s.Do("GET", at("download", code+"/main.js"), nil, super).Header.Get("Location"), "// <b>hi</b>"},
		{303, s.Do("POST", page+"download", url.Values{"path": {code + "/main.js", code + "/empty.js"}}, super).Header.Get("Location"), "PK"},
	} {
		if !strings.HasPrefix(res.url, "/api/_c/files/v1/share/") {
			t.Fatalf("sent to %q", res.url)
		}
		got := s.Do("GET", res.url, nil, nil)
		if text := s.Body(got); got.StatusCode != 200 || !strings.HasPrefix(text, res.text) || strings.Contains(text, secret) {
			t.Errorf("%s: %d %q", res.url, got.StatusCode, text)
		}
	}

	// accounts that aren't superusers have no such page
	user := s.SignedIn(devusers.UserEmail)
	for _, p := range []string{page, at("view", code+"/main.js"), at("download", code+"/main.js")} {
		s.Page(p, user, 404, nil, nil)
	}
}
