package files_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	_ "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	apitokens "pocketone.dev/ext/api-tokens"
	issuev1 "pocketone.dev/ext/contracts/api-tokens/issue/v1"
	filesv1 "pocketone.dev/ext/contracts/files/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/files"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/scopes"
)

const (
	api    = "/api/_c/files/v1"
	secret = "SECRET-7f3a"
)

// site is an app served over HTTP, in a folder laid out as a real one.
type site struct {
	*testing.T
	app    core.App
	dir    string
	url    string
	client *http.Client
	super  string // a superuser's token
}

func serve(t *testing.T) *site {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	for name, text := range map[string]string{
		"pb_hooks/main.pb.js":   "// hooks",
		"pb_hooks/.env":         secret,
		"pb_public/index.html":  "<script>alert(1)</script>",
		"pb_public/logo.png":    "\x89PNG\r\n\x1a\n\x00\x00",
		"pb_public/größe 1.txt": "größe",
		"pb_data/note.txt":      secret,
		"logs/exec.log":         "one\ntwo\nthree\n",
	} {
		write(t, filepath.Join(dir, name), text)
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(dir, "pb_data")})
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New(), apitokens.New(apitokens.Config{}), files.New()}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var h http.Handler
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(e *core.ServeEvent) error {
		h, err = e.Router.BuildMux()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s := &site{T: t, app: app, dir: dir, url: srv.URL, client: &http.Client{Transport: &http.Transport{DisableCompression: true}}}
	s.super = s.jwt(s.account(core.CollectionNameSuperusers))
	return s
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (s *site) account(collection string) *core.Record {
	s.Helper()
	c, err := s.app.FindCollectionByNameOrId(collection)
	if err != nil {
		s.Fatal(err)
	}
	r := core.NewRecord(c)
	r.SetEmail("someone@example.com")
	r.SetPassword("password12")
	if err := s.app.Save(r); err != nil {
		s.Fatal(err)
	}
	return r
}

func (s *site) jwt(r *core.Record) string {
	s.Helper()
	tok, err := r.NewAuthToken()
	if err != nil {
		s.Fatal(err)
	}
	return tok
}

type answer struct {
	*http.Response
	text string
	err  error // reading the body
}

func (s *site) do(method, path, token string, body any) answer {
	s.Helper()
	var in io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.url+path, in)
	if err != nil {
		s.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := s.client.Do(req)
	if err != nil {
		s.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return answer{res, string(b), err}
}

func (s *site) into(a answer, out any) {
	s.Helper()
	if a.StatusCode != http.StatusOK {
		s.Fatalf("%s %s: %d %s", a.Request.Method, a.Request.URL.Path, a.StatusCode, a.text)
	}
	if err := json.Unmarshal([]byte(a.text), out); err != nil {
		s.Fatal(err)
	}
}

func q(pairs ...string) string {
	v := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		v.Add(pairs[i], pairs[i+1])
	}
	return "?" + v.Encode()
}

func (s *site) link(token string, paths ...string) filesv1.Shared {
	s.Helper()
	var l filesv1.Shared
	s.into(s.do("POST", api+"/share", token, map[string]any{"paths": paths}), &l)
	return l
}

// every operation that needs a caller
func operations() []struct{ method, path string } {
	return []struct{ method, path string }{
		{"GET", api}, {"GET", api + q("path", "pb_hooks")}, {"GET", api + "/text" + q("path", "pb_hooks/main.pb.js")},
		{"GET", api + "/download" + q("paths", "pb_hooks")}, {"POST", api + "/share"},
	}
}

func TestOnlySuperusers(t *testing.T) {
	s := serve(t)
	user := s.account("users")
	super, err := s.app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "someone@example.com")
	if err != nil {
		t.Fatal(err)
	}
	// a scope that lets a token in everywhere under /api/ still isn't the scope for files
	if err := scopesv1.DeclareApp(s.app, "test", scopesv1.Scope{Name: "notes", Label: "Notes", Paths: []string{"/api/"}}); err != nil {
		t.Fatal(err)
	}
	token := func(owner *core.Record, scopes ...string) string {
		got, err := issuev1.Contract.Must(s.app).Issue(owner, issuev1.Options{Name: "t", Scopes: scopes})
		if err != nil {
			t.Fatal(err)
		}
		return got.Secret
	}
	for _, who := range []struct {
		name, token string
		status      int
	}{
		{"nobody", "", 401},
		{"a wrong token", "nonsense", 401},
		{"a user", s.jwt(user), 403},
		{"a superuser", s.super, 200},
		{"a superuser's token", token(super), 200},
		{"a superuser's token for files", token(super, "files"), 200},
		{"a superuser's token to read files", token(super, "files:read"), 200},
		{"a superuser's token for something else", token(super, "notes"), 403},
	} {
		for _, op := range operations() {
			var body any
			if op.method == "POST" {
				body = map[string]any{"paths": []string{"pb_hooks"}}
			}
			if a := s.do(op.method, op.path, who.token, body); a.StatusCode != who.status {
				t.Errorf("%s, %s %s: %d %s", who.name, op.method, op.path, a.StatusCode, a.text)
			}
		}
	}
}

// The provider turns away anyone but a superuser by itself, whatever the app's policy lets through.
func TestPolicyCannotOpenItToOthers(t *testing.T) {
	s := serve(t)
	f, ctx := filesv1.Contract.Must(s.app), context.Background()
	if _, err := f.List(ctx, extkit.Internal, filesv1.ListInput{}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []extkit.Auth{{}, {Kind: "record", Collection: "users", RecordID: "x"}, {Kind: "token", Collection: "users", Scopes: []string{"files"}}} {
		if _, err := f.List(ctx, a, filesv1.ListInput{}); err == nil {
			t.Errorf("%+v got in", a)
		}
	}
}

func TestListAndRead(t *testing.T) {
	s := serve(t)
	var l filesv1.List
	s.into(s.do("GET", api, s.super, nil), &l)
	if len(l.Entries) != 4 || l.Entries[0].Name != "logs" {
		t.Fatalf("%+v", l)
	}
	s.into(s.do("GET", api+q("path", "pb_data", "limit", "1"), s.super, nil), &l)
	if len(l.Entries) != 1 || l.Next == "" || l.Total < 2 {
		t.Fatalf("%+v", l)
	}

	read := func(pairs ...string) filesv1.Text {
		t.Helper()
		var x filesv1.Text
		s.into(s.do("GET", api+"/text"+q(pairs...), s.super, nil), &x)
		return x
	}
	if x := read("path", "pb_public/index.html"); x.Text != "<script>alert(1)</script>" || x.Next != 0 || x.Size != 25 {
		t.Errorf("%+v", x)
	}
	if x := read("path", "logs/exec.log", "offset", "-8"); x.Text != "three\n" || x.Offset != 8 || x.Next != 0 {
		t.Errorf("a log's end: %+v", x)
	}
	if x := read("path", "logs/exec.log", "offset", "-9999"); x.Text != "one\ntwo\nthree\n" || x.Offset != 0 {
		t.Errorf("a whole log: %+v", x)
	}
	if x := read("path", "logs/exec.log", "offset", "9999"); x.Text != "" || x.Next != 0 {
		t.Errorf("past the end: %+v", x)
	}
	// part by part, characters stay whole
	const text = "aé漢😀 größe\n"
	write(t, filepath.Join(s.dir, "pb_hooks/text.txt"), strings.Repeat(text, 5))
	for _, limit := range []string{"4", "5", "6", "7"} {
		got, at := "", "0"
		for range 200 {
			x := read("path", "pb_hooks/text.txt", "offset", at, "limit", limit)
			got += x.Text
			if x.Next == 0 {
				break
			}
			at = json.Number(jsonOf(x.Next)).String()
		}
		if got != strings.Repeat(text, 5) {
			t.Errorf("limit %s: %q", limit, got)
		}
	}

	for path, status := range map[string]int{
		"pb_public/logo.png": 415, "pb_data/note.txt": 403, "pb_hooks/.env": 403, "../secret": 403, "pb_hooks": 400, "pb_hooks/x": 404, "": 403,
	} {
		a := s.do("GET", api+"/text"+q("path", path), s.super, nil)
		if a.StatusCode != status || strings.Contains(a.text, secret) {
			t.Errorf("%q: %d %s", path, a.StatusCode, a.text)
		}
	}
	for _, bad := range []string{q("path", "logs/exec.log", "limit", "9999999"), q("path", "logs/exec.log", "limit", "-1"), q("path", "logs/exec.log", "offset", "x")} {
		if a := s.do("GET", api+"/text"+bad, s.super, nil); a.StatusCode != 400 {
			t.Errorf("%s: %d", bad, a.StatusCode)
		}
	}
	// encodings a path can come in with, on the raw address
	for _, raw := range []string{"path=%2e%2e%2fsecret", "path=pb_hooks/%252e%252e/pb_data/note.txt", "path=pb_data%2fnote.txt", "path=PB_data/note.txt", "path=pb_hooks%5c..%5cpb_data%5cnote.txt", "path=pb_hooks%00/../pb_data/note.txt", "path=pb_hooks/main.pb.js&path=pb_data/note.txt"} {
		if a := s.do("GET", api+"/text?"+raw, s.super, nil); strings.Contains(a.text, secret) {
			t.Errorf("%s: %s", raw, a.text)
		}
	}
}

func jsonOf(v any) string { b, _ := json.Marshal(v); return string(b) }

func safeDownload(t *testing.T, a answer, name string) {
	t.Helper()
	h := a.Header
	if a.StatusCode != 200 || a.err != nil {
		t.Fatalf("%d %v %s", a.StatusCode, a.err, a.text)
	}
	if ct := h.Get("Content-Type"); ct != "application/octet-stream" && ct != "application/zip" {
		t.Errorf("Content-Type %q", ct)
	}
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("headers %v", h)
	}
	if d := h.Get("Content-Disposition"); !strings.HasPrefix(d, "attachment") || !strings.Contains(d, name) {
		t.Errorf("Content-Disposition %q", d)
	}
}

func TestDownload(t *testing.T) {
	s := serve(t)
	a := s.do("GET", api+"/download"+q("paths", "pb_public/index.html"), s.super, nil)
	safeDownload(t, a, "index.html")
	if a.text != "<script>alert(1)</script>" || a.ContentLength != 25 {
		t.Errorf("%d %q", a.ContentLength, a.text)
	}
	safeDownload(t, s.do("GET", api+"/download"+q("paths", "pb_public/größe 1.txt"), s.super, nil), "gr%C3%B6%C3%9Fe%201.txt")

	a = s.do("GET", api+"/download"+q("paths", "pb_hooks", "paths", "pb_public"), s.super, nil)
	safeDownload(t, a, "files.zip")
	z, err := zip.NewReader(strings.NewReader(a.text), int64(len(a.text)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 4 || strings.Contains(a.text, secret) {
		t.Errorf("%d files", len(z.File))
	}
	for _, p := range []string{"pb_data", "pb_data/note.txt", "pb_hooks/.env", "../x", ""} {
		if a := s.do("GET", api+"/download"+q("paths", "pb_public", "paths", p), s.super, nil); a.StatusCode == 200 {
			t.Errorf("%q: %d bytes", p, len(a.text))
		}
	}
	if a := s.do("GET", api+"/download", s.super, nil); a.StatusCode != 400 {
		t.Errorf("nothing picked: %d", a.StatusCode)
	}
}

func TestLinks(t *testing.T) {
	s := serve(t)
	l := s.link(s.super, "pb_public/index.html")
	if l.Name != "index.html" || l.Files != 1 || l.Size != 25 || time.Until(l.Expires) > 6*time.Minute || time.Until(l.Expires) < 4*time.Minute {
		t.Errorf("%+v", l)
	}
	if a := s.do("HEAD", l.URL, "", nil); a.StatusCode != 405 {
		t.Errorf("HEAD: %d", a.StatusCode)
	}
	safeDownload(t, s.do("GET", l.URL, "", nil), "index.html")
	if a := s.do("GET", l.URL, "", nil); a.StatusCode != 404 {
		t.Errorf("a second time: %d", a.StatusCode)
	}
	if a := s.do("GET", api+"/share/guess", s.super, nil); a.StatusCode != 404 {
		t.Errorf("a guess: %d", a.StatusCode)
	}
	if a := s.do("POST", api+"/share", s.super, map[string]any{"paths": []string{"pb_data/note.txt"}}); a.StatusCode != 403 {
		t.Errorf("a link to the data folder: %d", a.StatusCode)
	}

	// what was fine when the link was made is checked again when it's used
	l = s.link(s.super, "pb_hooks/main.pb.js")
	if err := os.Remove(filepath.Join(s.dir, "pb_hooks/main.pb.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../pb_data/note.txt", filepath.Join(s.dir, "pb_hooks/main.pb.js")); err != nil {
		t.Skip(err)
	}
	if a := s.do("GET", l.URL, "", nil); a.StatusCode == 200 || strings.Contains(a.text, secret) {
		t.Errorf("a file swapped for a link: %d", a.StatusCode)
	}
}

func TestLinkEndsWithItsSuperuser(t *testing.T) {
	s := serve(t)
	l := s.link(s.super, "pb_public/index.html")
	// superusers only from an address that isn't this one
	s.app.Settings().SuperuserIPs = []string{"10.1.2.3", "10.9.0.0/16"}
	if a := s.do("GET", l.URL, "", nil); a.StatusCode != 404 {
		t.Errorf("from another address: %d", a.StatusCode)
	}
	s.app.Settings().SuperuserIPs = []string{"127.0.0.0/8", "::1"}
	if a := s.do("GET", l.URL, "", nil); a.StatusCode != 200 {
		t.Errorf("from an allowed address: %d %s", a.StatusCode, a.text)
	}
	s.app.Settings().SuperuserIPs = nil

	l = s.link(s.super, "pb_public/index.html")
	other := s.app
	c, _ := other.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	second := core.NewRecord(c) // PocketBase keeps the last superuser
	second.SetEmail("second@example.com")
	second.SetPassword("password12")
	if err := other.Save(second); err != nil {
		t.Fatal(err)
	}
	first, _ := other.FindAuthRecordByEmail(core.CollectionNameSuperusers, "someone@example.com")
	first.SetPassword("another-password")
	if err := other.Save(first); err != nil {
		t.Fatal(err)
	}
	if a := s.do("GET", l.URL, "", nil); a.StatusCode != 404 {
		t.Errorf("after a new password: %d", a.StatusCode)
	}
	l = s.link(s.jwt(first), "pb_public/index.html")
	if err := other.Delete(first); err != nil {
		t.Fatal(err)
	}
	if a := s.do("GET", l.URL, "", nil); a.StatusCode != 404 {
		t.Errorf("after its superuser was deleted: %d", a.StatusCode)
	}
}

// Two ZIPs at once; a client that leaves frees its place.
func TestZIPsAtOnce(t *testing.T) {
	s := serve(t)
	big := make([]byte, 8<<20)
	for i := range big {
		big[i] = byte(i * 7919 >> 3)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "pb_public/big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	f := filesv1.Contract.Must(s.app)
	in := filesv1.DownloadInput{Paths: []string{"pb_public"}}
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	a, err := f.Download(ctx, extkit.Internal, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.Download(context.Background(), extkit.Internal, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Download(context.Background(), extkit.Internal, in); err == nil {
		t.Fatal("a third ZIP")
	}
	leave() // without closing the body
	if _, err := io.Copy(io.Discard, a.Body); err == nil {
		t.Error("it ended as if it were whole")
	}
	b.Body.Close()
	for i := 0; ; i++ {
		c, err := f.Download(context.Background(), extkit.Internal, in)
		if err == nil {
			c.Body.Close()
			break
		}
		if i > 200 {
			t.Fatal("their places are still taken")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTools(t *testing.T) {
	s := serve(t)
	got := map[string]extkit.Tool{}
	for _, tool := range extkit.ProvidedTools(s.app) {
		if tool.Contract == "files/v1" {
			got[tool.Op] = tool
		}
	}
	if len(got) != 3 || !got["list"].ReadOnly || !got["read"].ReadOnly || !got["share"].ReadOnly {
		t.Fatalf("%v", got)
	}
	out, err := got["read"].Call(context.Background(), extkit.Internal, json.RawMessage(`{"path":"logs/exec.log","offset":-8}`))
	if err != nil || out.(filesv1.Text).Text != "three\n" {
		t.Errorf("%+v %v", out, err)
	}
	if _, err := got["read"].Call(context.Background(), extkit.Internal, json.RawMessage(`{"path":"pb_data/note.txt"}`)); err == nil {
		t.Error("an agent read the data folder")
	}
}
