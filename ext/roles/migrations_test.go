package roles_test

import (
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
	_ "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/js"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
)

const define = `$roles.define({
  roles: [{ name: 'editor', label: 'Editor', scopes: ['posts'] }],
  collections: ['staff'],
})`

const first1 = `migrate((app) => {
  app.save(new Collection({ name: 'staff', type: 'auth' }))
  ` + define + `
  app.save(new Collection({ name: 'posts', type: 'base', listRule: '@request.auth.scopes ?= "posts"' }))
  const c = app.findCollectionByNameOrId('staff'), r = new Record(c, { email: 'e@example.com' })
  r.setPassword('password123')
  app.save(r)
  $roles.assign(r, ['editor'])
})`

// open is an app on dir, as the binary builds it, up to the point where migrations run.
func open(t *testing.T, dir string, files map[string]string) *core.BaseApp {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(dir, "pb_data")})
	exts := []extkit.Extension{kv.New(), scopes.New(), roles.New()}
	_, err := extkit.Setup(app, exts, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsvm.Register(app, jsvm.Config{HooksDir: filepath.Join(dir, "pb_hooks"), MigrationsDir: filepath.Join(dir, "pb_migrations"), TypesDir: dir,
		OnInit: func(rt js.Runtime) { extkit.BindJS(app, rt, exts...) }}); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeApp(app) })
	return app
}

func closeApp(app *core.BaseApp) {
	_ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ResetBootstrapState() })
}

// A fresh folder's first migration can use $roles. The first command on it is either `superuser upsert`, which runs
// PocketBase's own migrations before the superuser is saved and the app's later, or `serve`, which runs all of them.
func TestDefineInAFirstMigration(t *testing.T) {
	saved := core.AppMigrations
	t.Cleanup(func() { core.AppMigrations = saved })
	for _, order := range []string{"serve first", "superuser first"} {
		t.Run(order, func(t *testing.T) {
			core.AppMigrations = core.MigrationsList{}
			dir := t.TempDir()
			files := map[string]string{"pb_migrations/1_first.js": first1, "pb_hooks/main.pb.js": `
				$scopes.declare({ pages: { label: 'Edit pages', description: 'All of them' }, posts: 'Write posts' }, { group: 'Blog' })
				for (const bad of [['pages'], { 'Bad Name': 'x' }, { 'x@all': 'x' }, { x: '' }, { posts: 'Again' }, undefined]) {
					try { $scopes.declare(bad); throw 'taken' } catch (e) { if (e === 'taken') throw new Error('took ' + JSON.stringify(bad)) }
				}
				routerAdd('GET', '/who', (e) => e.json(200, {
				can: $scopes.can(e.auth, 'posts'), cannot: $scopes.can(e.auth, 'pages'), names: $roles.names(e.auth), all: $scopes.list().filter((s) => s.group == 'Blog').map((s) => s.name + ': ' + s.label) }))`}
			app := open(t, dir, files)
			if order == "superuser first" {
				if err := app.RunSystemMigrations(); err != nil {
					t.Fatal(err)
				}
				supers, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
				if err != nil {
					t.Fatal(err)
				}
				su := core.NewRecord(supers)
				su.SetEmail("test@example.com")
				su.SetPassword("password123")
				if err := app.Save(su); err != nil {
					t.Fatal(err)
				}
				closeApp(app)
				core.AppMigrations = core.MigrationsList{}
				app = open(t, dir, nil)
			}
			if err := app.RunAllMigrations(); err != nil {
				t.Fatal(err)
			}
			r, err := apis.NewRouter(app)
			if err != nil {
				t.Fatal(err)
			}
			var h http.Handler
			if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r, Server: &http.Server{}}, func(e *core.ServeEvent) (err error) {
				h, err = e.Router.BuildMux()
				return err
			}); err != nil {
				t.Fatal(err)
			}
			editor, err := app.FindAuthRecordByEmail("staff", "e@example.com")
			if err != nil {
				t.Fatal(err)
			}
			token, err := editor.NewAuthToken()
			if err != nil {
				t.Fatal(err)
			}
			for who, want := range map[string]string{
				token: `{"all":["pages: Edit pages","posts: Write posts"],"can":true,"cannot":false,"names":["editor"]}`,
				"":    `"can":false,"cannot":false,"names":[]`,
			} {
				req := httptest.NewRequest("GET", "/who", nil)
				req.Header.Set("Authorization", who)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				var got map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatal(err)
				}
				if b, _ := json.Marshal(got); rec.Code != 200 || !strings.Contains(string(b), want) { // with sorted keys
					t.Errorf("%d %s", rec.Code, b)
				}
			}
		})
	}
}

// Later migrations add to what's there, and one that fails leaves nothing behind.
func TestLaterMigrations(t *testing.T) {
	saved := core.AppMigrations
	t.Cleanup(func() { core.AppMigrations = saved })
	dir := t.TempDir()
	start := func(files map[string]string) (*core.BaseApp, error) {
		core.AppMigrations = core.MigrationsList{}
		app := open(t, dir, files)
		return app, app.RunAllMigrations()
	}
	app, err := start(map[string]string{"pb_migrations/1_first.js": first1})
	if err != nil {
		t.Fatal(err)
	}
	role, err := app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
	if err != nil {
		t.Fatal(err)
	}
	role.Set("label", "Redakteur")
	if err := app.Save(role); err != nil {
		t.Fatal(err)
	}
	closeApp(app)

	second := "migrate((app) => {\n" + define + "\n$roles.define({ roles: [{ name: 'admin', scopes: ['posts', 'pages'] }] })\n"
	files := map[string]string{"pb_migrations/2_second.js": second + "app.save(new Collection({ name: 'clients', type: 'auth' }))\n$roles.define({ collections: ['clients'] })\nthrow new Error('it failed') })"}
	app, err = start(files)
	if err == nil || !strings.Contains(err.Error(), "it failed") {
		t.Fatalf("the failing migration: %v", err)
	}
	names := func() (out []string) {
		all, err := app.FindAllRecords(roles.RolesCollection)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range all {
			out = append(out, r.GetString("name")+"/"+r.GetString("label"))
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(names(), []string{"editor/Redakteur"}) {
		t.Errorf("after the failure: %q", names())
	}
	if _, err := app.FindCollectionByNameOrId("clients"); err == nil {
		t.Error("the failed migration's collection is there")
	}
	closeApp(app)

	files["pb_migrations/2_second.js"] = second + "})"
	if app, err = start(files); err != nil {
		t.Fatal(err)
	}
	if got := names(); len(got) != 2 || got[1] != "editor/Redakteur" {
		t.Errorf("roles %q", got)
	}
	closeApp(app)

	// a mistake in what it's given says what
	files["pb_migrations/3_third.js"] = "migrate(() => $roles.define({ permissions: [] }))"
	if _, err = start(files); err == nil || !strings.Contains(err.Error(), `"permissions"`) {
		t.Errorf("an unknown key: %v", err)
	}
}
