package scopes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	kvv1 "pocketone.dev/ext/contracts/kv/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/js"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/settings"
	"pocketone.dev/ext/superdash/superdashtest"
)

// mail is an extension that declares scopes.
type mail []scopesv1.Scope

func (mail) Name() string { return "mail" }
func (m mail) Register(app core.App, _ extkit.Config) error {
	scopesv1.Declare(app, "mail", m...)
	return nil
}

type site struct {
	t   *testing.T
	app *tests.TestApp
	h   http.Handler
}

// start is an app with hooks (by file name), up to where it serves.
func start(t *testing.T, hooks map[string]string, more ...extkit.Extension) (*site, error) {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	dir := t.TempDir()
	for name, text := range hooks {
		if err := os.MkdirAll(filepath.Join(dir, "pb_hooks"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pb_hooks", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exts := append([]extkit.Extension{kv.New(), settings.New(), scopes.New()}, more...)
	if _, err := extkit.Setup(app, exts, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := jsvm.Register(app, jsvm.Config{HooksDir: filepath.Join(dir, "pb_hooks"), MigrationsDir: filepath.Join(dir, "pb_migrations"), TypesDir: dir, HooksPoolSize: 2,
		OnInit: func(rt js.Runtime) { extkit.BindJS(app, rt, exts...) }}); err != nil {
		return nil, err
	}
	s := &site{t: t, app: app}
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	return s, app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(e *core.ServeEvent) (err error) {
		s.h, err = e.Router.BuildMux()
		return err
	})
}

func (s *site) account(collection, email string) *core.Record {
	s.t.Helper()
	c, err := s.app.FindCollectionByNameOrId(collection)
	if err != nil {
		s.t.Fatal(err)
	}
	r := core.NewRecord(c)
	r.SetEmail(email)
	r.SetPassword("password123")
	if err := s.app.Save(r); err != nil {
		s.t.Fatal(err)
	}
	return r
}

func (s *site) get(as *core.Record, path string) (int, string) {
	s.t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	if as != nil {
		token, err := as.NewAuthToken()
		if err != nil {
			s.t.Fatal(err)
		}
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestDeclareInHooks(t *testing.T) {
	t.Parallel()
	s, err := start(t, map[string]string{
		"a.pb.js": `
			$scopes.declare({
				posts: { label: 'Edit posts', description: 'Anyone\'s.', for: ['users'], paths: ['/api/x'], methods: ['get'], values: 'a post id' },
				'posts:publish': 'Publish posts',
			}, { group: 'Blog' })
			$scopes.declare({ staff: { label: 'Staff', collections: ['_superusers'] } })
			routerAdd('GET', '/can/{name}', (e) => e.json(200, { can: $scopes.can(e.auth, e.request.pathValue('name')), values: $scopes.values(e.auth, 'posts') }))
			routerAdd('GET', '/publish', (e) => e.string(200, 'published'), $scopes.require('posts:publish'))
			routerAdd('GET', '/posts', (e) => e.string(200, 'edited'), $scopes.require('posts'))
			routerAdd('GET', '/list', (e) => e.json(200, $scopes.list().filter((s) => !s.name.startsWith('settings'))))`,
		"b.pb.js": `$scopes.declare({ pages: 'Edit pages' })`,
	}, mail{{Name: "mail:send", Label: "Send"}})
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	if _, body := s.get(nil, "/list"); json.Unmarshal([]byte(body), &list) != nil {
		t.Fatal(body)
	}
	names := []string{}
	for _, l := range list {
		names = append(names, l["name"].(string))
	}
	if !slices.Equal(names, []string{"mail:send", "pages", "posts", "posts:publish", "staff"}) {
		t.Fatalf("declared %v", names)
	}
	if b, _ := json.Marshal(list[2]); string(b) != `{"assignable":true,"collections":[],"description":"Anyone's.","extension":"","for":["users"],"group":"Blog","label":"Edit posts","methods":["GET"],"name":"posts","paths":["/api/x"],"values":"a post id"}` {
		t.Errorf("%s", b)
	}
	if list[0]["group"] != "Mail" || list[0]["extension"] != "mail" || list[4]["assignable"] != false {
		t.Errorf("%v", list)
	}

	user, client, super := s.account("users", "u@example.com"), s.account("clients", "c@example.com"), s.account(core.CollectionNameSuperusers, "s@example.com")
	for _, c := range []struct {
		who  *core.Record
		path string
		code int
		body string
	}{
		{user, "/can/posts", 200, `"all":true`},
		{user, "/can/posts:read", 200, `"can":true`},
		{user, "/can/posts:publish", 200, `"can":false`}, // posts covers only posts:read
		{user, "/can/pages", 200, `"can":false`},
		{client, "/can/posts", 200, `"all":false`},
		{nil, "/can/posts", 200, `"can":false`},
		{super, "/can/pages", 200, `"can":true`},
		{user, "/posts", 200, "edited"},
		{client, "/posts", 403, "posts scope"},
		{nil, "/posts", 401, ""},
		{client, "/publish", 403, ""},
		{super, "/publish", 200, "published"},
	} {
		if code, body := s.get(c.who, c.path); code != c.code || !strings.Contains(body, c.body) {
			t.Errorf("%s: %d %s", c.path, code, body)
		}
	}
}

// A name that's declared already stops the app, and the message says where both are.
func TestDeclaredTwice(t *testing.T) {
	t.Parallel()
	posts := `$scopes.declare({ posts: 'Edit posts' })`
	for name, c := range map[string]struct {
		hooks map[string]string
		ext   mail
		want  []string
	}{
		"in one file":              {map[string]string{"a.pb.js": posts + "\n" + posts}, nil, []string{`"posts" is declared twice in pb_hooks/a.pb.js`}},
		"in two":                   {map[string]string{"a.pb.js": posts, "b.pb.js": posts}, nil, []string{`"posts" is declared twice`, "pb_hooks/a.pb.js", "pb_hooks/b.pb.js"}},
		"an extension's":           {map[string]string{"a.pb.js": `$scopes.declare({ 'mail:send': 'x' })`}, mail{{Name: "mail:send", Label: "Send"}}, []string{`"mail:send" is declared twice`, "the mail extension", "pb_hooks/a.pb.js"}},
		"an extension's own":       {nil, mail{{Name: "mail", Label: "Mail"}, {Name: "mail", Label: "Mail"}}, []string{`"mail" is declared twice in the mail extension`}},
		"a contract's":             {map[string]string{"a.pb.js": `$scopes.declare({ settings: 'x' })`}, nil, []string{`"settings" in pb_hooks/a.pb.js`, "PocketOne's own"}},
		"an extension's bad name":  {nil, mail{{Name: "post", Label: "x"}}, []string{`must be "mail" or start with "mail:"`}},
		"an extension's no label":  {nil, mail{{Name: "mail"}}, []string{"no label"}},
		"a collection that's gone": {map[string]string{"a.pb.js": `$scopes.declare({ x: { label: 'x', for: ['nope'] } })`}, nil, []string{`"nope" isn't an auth collection`}},
		"superusers":               {map[string]string{"a.pb.js": `$scopes.declare({ x: { label: 'x', for: ['_superusers'] } })`}, nil, []string{"superusers hold every scope"}},
	} {
		_, err := start(t, c.hooks, c.ext)
		for _, want := range c.want {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %s", name, err, want)
			}
		}
	}
}

func TestBadDeclarations(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		`['posts']`:                          "an object of names",
		`undefined`:                          "an object of names",
		`{ posts: '' }`:                      "say what",
		`{ posts: { description: 'x' } }`:    "say what",
		`{ posts: { label: 'x', for: 'a' }}`: "for must be a list",
		`{ posts: { label: 'x', nope: 1 } }`: "nope",
		`{ posts: { label: 'x', nope: '' }}`: `there is no "nope"`,
		`{ 'Bad Name': 'x' }`:                "isn't a scope's name",
		`{ 'posts@all': 'x' }`:               "only an extension's",
		`{ posts: 'x' }, { grup: 'x' }`:      `no option "grup"`,
	} {
		if _, err := start(t, map[string]string{"a.pb.js": "$scopes.declare(" + text + ")"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

// API rules read what the account holds, from every source, within what it's limited to.
func TestRuleField(t *testing.T) {
	t.Parallel()
	s, err := start(t, map[string]string{"a.pb.js": `$scopes.declare({ posts: { label: 'x', for: ['users'] }, drafts: 'x' })`})
	if err != nil {
		t.Fatal(err)
	}
	scopesv1.AddSource(s.app, func(_ core.App, account *core.Record) ([]string, error) {
		if account.Email() == "source@example.com" {
			return []string{"drafts", "later", "settings", "*", "Bad Name"}, nil
		}
		return nil, nil
	})
	user, more := s.account("users", "u@example.com"), s.account("users", "source@example.com")
	for rule, want := range map[string][2]bool{
		`@request.auth.scopes ?= "posts"`:                                          {true, true},
		`@request.auth.scopes ?= "posts:read"`:                                     {true, true},
		`@request.auth.scopes ?= "drafts"`:                                         {false, true},
		`@request.auth.scopes ?= "posts" && @request.auth.scopes ?= "drafts"`:      {false, true},
		`@request.auth.scopes ?= "later"`:                                          {false, true}, // a page may declare it yet
		`@request.auth.scopes ?= "settings"`:                                       {false, false},
		`@request.auth.scopes ?= "*"`:                                              {false, false},
		`@request.auth.scopes ?= "post"`:                                           {false, false},
		`@request.auth.collectionName = "users" && @request.auth.scopes ?= "nope"`: {false, false},
	} {
		c := core.NewBaseCollection("notes" + core.GenerateDefaultRandomId())
		c.ListRule = types.Pointer(rule)
		if err := s.app.Save(c); err != nil {
			t.Fatal(err)
		}
		if err := s.app.Save(core.NewRecord(c)); err != nil {
			t.Fatal(err)
		}
		for i, who := range []*core.Record{user, more} {
			if _, body := s.get(who, "/api/collections/"+c.Name+"/records"); strings.Contains(body, `"totalItems":1`) != want[i] {
				t.Errorf("%s for %s: %s", rule, who.Email(), body)
			}
		}
		if _, body := s.get(nil, "/api/collections/"+c.Name+"/records"); !strings.Contains(body, `"totalItems":0`) {
			t.Errorf("%s signed out: %s", rule, body)
		}
	}
}

// What was saved while the extension was called Access still counts, and moves with the next save.
func TestSettingsFromAccess(t *testing.T) {
	t.Parallel()
	s, err := start(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := scopesv1.Contract.Must(s.app).(*scopes.Policy)
	old := scopes.Stored{Rows: []scopes.RowConfig{{Who: "users", Grant: []string{"kv:read"}}}, Off: []string{"billing.owners"}}
	if err := kvv1.SetObject(s.app, "_access/settings", old); err != nil {
		t.Fatal(err)
	}
	has := func(id string) bool {
		rows, err := p.Rows(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(rows, func(r scopesv1.Row) bool { return r.ID == id })
	}
	if !has("settings.1") {
		t.Fatal("the old row is lost")
	}
	if err := p.Save(scopes.Stored{Off: old.Off}); err != nil {
		t.Fatal(err)
	}
	var left any
	if found, err := kvv1.GetObject(s.app, "_access/settings", &left); found || err != nil {
		t.Errorf("the old key is still there: %v %v", left, err)
	}
	if has("settings.1") {
		t.Error("a removed row is back")
	}
}

// Page code runs again when a file of it changes, without the app starting again.
func TestDeclareInPages(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, kv.New(), scopes.New())
	names := func() string {
		var out []string
		for _, x := range scopesv1.List(s.App) {
			if x.Extension == "" && !x.Contract {
				out = append(out, x.Name+"="+x.Label)
			}
		}
		return strings.Join(out, " ")
	}
	user := s.SignedIn(devusers.UserEmail)
	page := func(status int) { t.Helper(); s.Page("/_/", user, status, nil, nil) }
	s.Write("blog/+superdash.ts", `$scopes.declare({ posts: 'Edit posts' })
export default {}`)
	s.Write("blog/index.ets", "blog")
	page(200)
	page(200) // not twice
	if got := names(); got != "posts=Edit posts" {
		t.Fatalf("declared %q", got)
	}
	s.Write("blog/+superdash.ts", `// moved
$scopes.declare({ posts: 'Write posts', drafts: 'See drafts' })
export default {}`)
	page(200)
	if got := names(); got != "drafts=See drafts posts=Write posts" {
		t.Fatalf("changed to %q", got)
	}
	s.Write("blog/+superdash.ts", "export default {}")
	s.Write("news/+superdash.ts", "$scopes.declare({ posts: 'Post news' })\nexport default {}") // to another file
	s.Write("news/index.ets", "news")
	page(200)
	if got := names(); !strings.Contains(got, "posts=Post news") {
		t.Fatalf("moved to %q", got)
	}
}
