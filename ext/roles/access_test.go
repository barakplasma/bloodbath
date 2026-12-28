package roles_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	apitokens "pocketone.dev/ext/api-tokens"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	settingsv1 "pocketone.dev/ext/contracts/settings/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/settings"
)

// full is a site with ext/scopes and ext/api-tokens beside roles.
func full(t *testing.T) *site {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), settings.New(), scopes.New(), apitokens.New(apitokens.Config{}), roles.New()}, nil, nil); err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, app: app, roles: rolesv1.Contract.Must(app)}
	s.ok(apitokens.EnsureSchema(app)) // the test app is already bootstrapped
	s.save(core.NewAuthCollection("staff"))
	s.ok(s.roles.Define(app, setup))
	return s
}

// serve builds the handler, after the test's scopes and collections are there.
func (s *site) serve() {
	s.t.Helper()
	r, err := apis.NewRouter(s.app)
	s.ok(err)
	s.ok(s.app.OnServe().Trigger(&core.ServeEvent{App: s.app, Router: r, Server: &http.Server{}}, func(e *core.ServeEvent) error {
		s.handler, err = e.Router.BuildMux()
		return err
	}))
}

func (s *site) grants(r *core.Record, scopes ...string) []string {
	s.t.Helper()
	a := extkit.Auth{Kind: "record", ID: r.Id, Collection: r.Collection().Name, RecordID: r.Id}
	if scopes != nil {
		a.Kind, a.Scopes = "token", scopes
	}
	gs, err := extkit.GrantsOf(context.Background(), s.app, a)
	s.ok(err)
	out := gs.Strings()
	slices.Sort(out)
	return out
}

// A row of the policy can name a role.
func TestAccessRow(t *testing.T) { // not parallel: it changes scopes.CacheFor
	{
		const where = `roles.name ?= 'editor'`
		s := full(t)
		editorOnly, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
		s.ok(err)
		editorOnly.Set("scopes", nil) // the row gives what the test looks at
		s.save(editorOnly)
		publishes, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "publisher")
		s.ok(err)
		publishes.Set("scopes", nil)
		s.save(publishes)
		rows, _ := json.Marshal(map[string]any{"rows": "staff where " + where + " => bulkmail:read"})
		sections := settingsv1.Contract.Must(s.app)
		if _, err := sections.Save(context.Background(), extkit.Internal, settingsv1.Change{Extension: "scopes", Values: rows}); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		editor, none, publisher := s.account("staff", "e@example.com", "editor"), s.account("staff", "n@example.com"), s.account("staff", "p@example.com", "publisher")
		client := s.account("clients", "c@example.com")
		holds := func(name string, r *core.Record, want bool) {
			t.Helper()
			if got := slices.Equal(s.grants(r), []string{"bulkmail:read"}); got != want {
				t.Errorf("%s: %s holds %q", where, name, s.grants(r))
			}
		}
		holds("an editor", editor, true)
		holds("no role", none, false)
		holds("a publisher", publisher, false)
		holds("another collection", client, false)
		// a token does what its scopes and the account's grants both allow
		if a, b := s.grants(editor, "kv:read"), s.grants(editor, "bulkmail"); len(a) != 0 || !slices.Equal(b, []string{"bulkmail:read"}) {
			t.Errorf("tokens hold %q and %q", a, b)
		}

		// a change to the account counts at once
		s.ok(s.roles.Assign(s.app, editor, nil))
		holds("the role taken away", editor, false)
		s.ok(s.roles.Assign(s.app, editor, []string{"editor"}))
		holds("and given back", editor, true)

		// a change to the role counts when the policy asks again, at most CacheFor later
		role, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
		s.ok(err)
		role.Set("name", "redactor")
		s.save(role)
		holds("the role changed, within CacheFor", editor, true)
		before := scopes.CacheFor
		scopes.CacheFor = 20 * time.Millisecond
		time.Sleep(40 * time.Millisecond)
		holds("the role changed, after CacheFor", editor, false)
		scopes.CacheFor = before

		// deleting a role changes its accounts, so it counts at once
		role.Set("name", "editor")
		s.save(role)
		s.ok(s.roles.Assign(s.app, editor, nil))
		s.ok(s.roles.Assign(s.app, editor, []string{role.GetString("name")}))
		holds("the role is back", editor, true)
		s.ok(s.app.Delete(role))
		holds("the role was deleted", editor, false)
	}
}

// A token acts with its owner's roles only where its scopes let the request in, and only as far as the roles' scopes are its own.
func TestTokens(t *testing.T) {
	t.Parallel()
	s := full(t)
	has := types.Pointer(`@request.auth.scopes ?= "posts"`)
	for _, name := range []string{"posts", "drafts"} {
		c := core.NewBaseCollection(name)
		c.ListRule, c.CreateRule = has, has
		s.save(c)
		s.save(core.NewRecord(c))
	}
	staff, err := s.app.FindCollectionByNameOrId("staff")
	s.ok(err)
	staff.UpdateRule = types.Pointer(`id = @request.auth.id`)
	s.save(staff)
	tk := apitokens.For(s.app)
	const posts, drafts = "/api/collections/posts/records", "/api/collections/drafts/records"
	s.ok(scopesv1.DeclareApp(s.app, "test", scopesv1.Scope{Name: "posts", Label: "Edit posts"},
		scopesv1.Scope{Name: "posts:read", Label: "Read posts", Paths: []string{posts}, Methods: []string{"GET"}},
		scopesv1.Scope{Name: "me", Label: "Change accounts", For: []string{"staff"}, Paths: []string{"/api/collections/staff/records"}}))
	s.serve()
	editor, none := s.account("staff", "e@example.com", "editor"), s.account("staff", "n@example.com")
	call := func(owner *core.Record, scopes []string, method, path, body string) (int, string) {
		t.Helper()
		secret, _, err := tk.Create(owner, apitokens.CreateOptions{Name: "test", Scopes: scopes})
		s.ok(err)
		return s.doWith("Bearer "+secret, method, path, jsonType, body)
	}
	read := []string{"posts:read", "posts"}
	if code, body := call(editor, read, "GET", posts, ""); code != 200 || !strings.Contains(body, `"totalItems":1`) {
		t.Errorf("inside the scope: %d %s", code, body)
	}
	if _, _, err := tk.Create(none, apitokens.CreateOptions{Name: "test", Scopes: read}); err == nil {
		t.Error("a token for scopes that its owner doesn't hold")
	}
	once := s.account("staff", "o@example.com", "editor")
	secret, _, err := tk.Create(once, apitokens.CreateOptions{Name: "test", Scopes: read})
	s.ok(err)
	s.ok(s.roles.Assign(s.app, once, nil))
	if code, body := s.doWith("Bearer "+secret, "GET", posts, jsonType, ""); code != 200 || !strings.Contains(body, `"totalItems":0`) {
		t.Errorf("a token whose owner lost the role: %d %s", code, body)
	}
	if code, body := call(editor, []string{"posts:read"}, "GET", posts, ""); code != 200 || !strings.Contains(body, `"totalItems":0`) {
		t.Errorf("the rule asks for a scope that isn't the token's: %d %s", code, body)
	}
	read = []string{"me"}
	for _, q := range [][2]string{{"POST", posts}, {"GET", drafts}, {"POST", drafts}, {"DELETE", "/api/collections/staff/records/" + editor.Id}, {"GET", "/api/collections/_roles_roles/records"}} {
		if code, body := call(editor, read, q[0], q[1], `{}`); code != 403 {
			t.Errorf("outside the scope, %s %s: %d %s", q[0], q[1], code, body)
		}
	}
	if code, _ := call(editor, nil, "POST", drafts, `{}`); code != 200 {
		t.Errorf("without scopes a token has its owner's: %d", code)
	}
	// nor does any token of an account give it a role
	for _, scopes := range [][]string{nil, {"me"}} {
		if code, _ := call(none, scopes, "PATCH", "/api/collections/staff/records/"+none.Id, `{"roles":["`+s.roleID("admin")+`"]}`); code != 200 {
			t.Errorf("update: %d", code)
		}
		s.has(none)
	}
}

// The rules a new app's users collection has: anyone signs up, and an account edits itself.
func TestStockUsers(t *testing.T) {
	t.Parallel()
	s := full(t)
	users, err := s.app.FindCollectionByNameOrId("users")
	s.ok(err)
	own := types.Pointer("id = @request.auth.id")
	users.ListRule, users.ViewRule, users.CreateRule, users.UpdateRule, users.DeleteRule, users.ManageRule = own, own, types.Pointer(""), own, own, nil
	s.save(users)
	s.ok(s.roles.Define(s.app, rolesv1.Setup{Collections: []string{"users"}}))
	s.serve()
	admin := s.roleID("admin")
	for _, key := range []string{"roles", "roles+", "+roles", "roles-"} {
		email := "x" + strings.Trim(strings.ReplaceAll(key, "+", "y"), "-") + key[len(key)-1:] + "@example.com"
		email = strings.NewReplacer("+", "p", "-", "m").Replace(email)
		body, _ := json.Marshal(map[string]any{key: []string{admin}, "email": email, "password": "password123", "passwordConfirm": "password123"})
		if code, res := s.do(nil, "POST", "/api/collections/users/records", jsonType, string(body)); code != 200 || strings.Contains(res, admin) {
			t.Fatalf("sign up with %s: %d %s", key, code, res)
		}
		me, err := s.app.FindAuthRecordByEmail("users", email)
		s.ok(err)
		s.has(me)
		if code, res := s.do(me, "PATCH", "/api/collections/users/records/"+me.Id, jsonType, `{"`+key+`":["`+admin+`"],"name":"Me"}`); code != 200 || strings.Contains(res, admin) {
			t.Fatalf("update with %s: %d %s", key, code, res)
		}
		s.has(me)
		s.can(me, "posts", false)
	}
}
