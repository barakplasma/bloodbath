package standard_test

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	apitokens "pocketone.dev/ext/api-tokens"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/standard"
)

// A role says what a person may do, and a token of theirs can be limited to part of it. API rules, $scopes.can and
// contracts all go by both.
func TestRolesAndTokens(t *testing.T) {
	app, h := newApp(t, standard.New(), map[string]string{"main.pb.js": `
		$scopes.declare({ 'posts:own': 'Own', 'posts:all': 'All', 'posts:publish': { label: 'Publish', paths: ['/api/can'] } }, { group: 'Blog' })
		$scopes.declare({ other: { label: 'Something else', for: ['*'], paths: ['/api/can', '/api/collections/posts/records', '/api/realtime'] } })
		routerAdd('GET', '/api/can/{name}', (e) => e.json(200, { can: $scopes.can(e.auth, e.request.pathValue('name')) }))
	`})
	roles, tokens := rolesv1.Contract.Must(app), apitokens.For(app)
	scopesv1.Declare(app, "remote", scopesv1.Scope{Name: "remote:read", Label: "See the app's status"})
	names := []string{"posts:own", "posts:all", "posts:publish", "settings"} // no role gives an extension's scope that it doesn't declare
	setup := rolesv1.Setup{Collections: []string{"users"},
		Roles: []rolesv1.Role{{Name: "author", Scopes: []string{"posts:own"}}, {Name: "editor", Scopes: names}}}
	if err := roles.Define(app, setup); err != nil {
		t.Fatal(err)
	}
	save := func(m core.Model) {
		t.Helper()
		if err := app.Save(m); err != nil {
			t.Fatal(err)
		}
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	has := func(n string) string { return `@request.auth.scopes ?= "` + n + `"` }
	posts := core.NewBaseCollection("posts")
	posts.Fields.Add(&core.TextField{Name: "title"}, &core.RelationField{Name: "owner", CollectionId: users.Id, MaxSelect: 1})
	own := `(` + has("posts:own") + ` && owner = @request.auth.id)`
	posts.CreateRule = types.Pointer(own)
	posts.UpdateRule = types.Pointer(own + " || " + has("posts:all"))
	posts.ViewRule = types.Pointer(has("posts:own") + " || " + has("posts:all"))
	posts.ListRule = posts.ViewRule
	posts.DeleteRule = types.Pointer("// " + has("posts:own") + "\n@request.auth.id != ''")
	save(posts)
	odd := core.NewBaseCollection("odd") // rules that fewer scopes could turn from no to yes, and one that asks for none
	odd.ListRule = types.Pointer(`@request.auth.scopes != "posts:all" || ` + has("posts:own"))
	odd.ViewRule = types.Pointer(`@request.auth.scopes = "posts:own"`)
	odd.CreateRule = types.Pointer(`@request.auth.id != ""`)
	save(odd)
	account := func(c, email string, rs ...string) *core.Record {
		col, _ := app.FindCollectionByNameOrId(c)
		u := core.NewRecord(col)
		u.SetEmail(email)
		u.SetPassword("password123")
		save(u)
		if len(rs) > 0 {
			if err := roles.Assign(app, u, rs); err != nil {
				t.Fatal(err)
			}
		}
		return u
	}
	author, editor, plain, super := account("users", "a@example.com", "author"), account("users", "e@example.com", "editor"),
		account("users", "p@example.com"), account("_superusers", "s@example.com")
	post := func(owner *core.Record) *core.Record {
		p := core.NewRecord(posts)
		p.Set("title", "One")
		p.Set("owner", owner.Id)
		save(p)
		return p
	}
	authors, editors := post(author), post(editor)

	call := func(bearer, method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	token := func(owner *core.Record, scopes ...string) string {
		t.Helper()
		secret, _, err := tokens.Create(owner, apitokens.CreateOptions{Name: "t", Scopes: scopes})
		if err != nil {
			t.Fatal(err)
		}
		return secret
	}
	// once is a token of someone who was an editor when it was made, and has only these roles now
	once := func(owner *core.Record, now []string, scopes ...string) string {
		t.Helper()
		if err := roles.Assign(app, owner, []string{"editor"}); err != nil {
			t.Fatal(err)
		}
		secret := token(owner, scopes...)
		if err := roles.Assign(app, owner, now); err != nil {
			t.Fatal(err)
		}
		return secret
	}
	want := func(what, bearer, method, path, body string, status int) {
		t.Helper()
		if got, res := call(bearer, method, path, body); got != status {
			t.Errorf("%s: %s %s: %d, want %d: %s", what, method, path, got, status, res)
		}
	}
	const records = "/api/collections/posts/records"
	mine := func(u *core.Record) string { return `{"title":"New","owner":"` + u.Id + `"}` }

	session, err := editor.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	want("a session", session, "PATCH", records+"/"+authors.Id, `{"title":"x"}`, 200)

	// limited to one of the editor's scopes
	k := token(editor, "posts:own")
	want("own", k, "POST", records, mine(editor), 200)
	want("own", k, "POST", records, mine(author), 400)
	want("own", k, "PATCH", records+"/"+editors.Id, `{"title":"x"}`, 200)
	want("own", k, "PATCH", records+"/"+authors.Id, `{"title":"x"}`, 404) // posts:all is the editor's, not the token's
	want("own", k, "GET", records, "", 200)
	want("a rule with the scope in a comment", k, "DELETE", records+"/"+editors.Id, "", 403)
	want("a rule that asks for none", k, "POST", "/api/collections/odd/records", `{}`, 403)
	want("a rule that isn't written with ?=", k, "GET", "/api/collections/odd/records", "", 400)
	want("a rule that isn't written with ?=", session, "GET", "/api/collections/odd/records", "", 400)
	want("a rule that reads them another way", k, "GET", "/api/collections/odd/records/x", "", 403)
	want("another collection", k, "GET", "/api/collections/users/records", "", 403)
	want("batch", k, "POST", "/api/batch", `{"requests":[]}`, 403)
	want("realtime", k, "POST", "/api/realtime", `{}`, 403)
	want("a new session", k, "POST", "/api/collections/users/auth-refresh", "", 403)
	want("a trailing slash", k, "GET", records+"/", "", 403)

	k = token(editor, "posts:all")
	want("all", k, "PATCH", records+"/"+authors.Id, `{"title":"x"}`, 200)
	want("all", k, "POST", records, mine(editor), 403)

	// a token gives nobody what their roles don't
	if _, _, err := tokens.Create(author, apitokens.CreateOptions{Name: "t", Scopes: []string{"posts:all"}}); err == nil {
		t.Error("an author has a token for posts:all")
	}
	k = once(author, []string{"author"}, "posts:own", "posts:all")
	want("an author's", k, "PATCH", records+"/"+authors.Id, `{"title":"x"}`, 200)
	want("an author's", k, "PATCH", records+"/"+editors.Id, `{"title":"x"}`, 404)
	want("someone without a role", once(plain, nil, "posts:all"), "PATCH", records+"/"+editors.Id, `{"title":"x"}`, 404)

	// $scopes.can
	can := func(what, bearer, name string, yes bool) {
		t.Helper()
		code, body := call(bearer, "GET", "/api/can/"+name, "")
		if code != 200 || strings.Contains(body, "true") != yes {
			t.Errorf("%s can %s: %d %s, want %v", what, name, code, body, yes)
		}
	}
	can("a session", session, "posts:all", true)
	can("a token without limits", token(editor), "posts:all", true)
	can("a limited token", token(editor, "posts:publish"), "posts:publish", true)
	can("a limited token", token(editor, "posts:publish"), "posts:all", false)
	can("an author's token", once(author, []string{"author"}, "posts:publish"), "posts:publish", false)
	can("a superuser's limited token", token(super, "posts:publish"), "posts:publish", true)
	can("a superuser's limited token", token(super, "posts:publish"), "posts:all", false)
	can("a token with a scope of another kind", token(editor, "other"), "posts:all", false)
	want("a token with a scope of another kind", token(editor, "other"), "PATCH", records+"/"+authors.Id, `{"title":"x"}`, 404)

	// contracts: a role gives a scope an extension declared, and a page's own "settings" isn't that extension's
	author2 := account("users", "a2@example.com", "author")
	fresh := func(u *core.Record) string { s, _ := u.NewAuthToken(); return s }
	want("before", fresh(author2), "GET", "/api/_c/remote/v1/status", "", 403)
	role, _ := app.FindFirstRecordByData("_roles_roles", "name", "author")
	role.Set("scopes", []string{"posts:own", "remote:read"})
	save(role)
	want("a role with the scope", fresh(author2), "GET", "/api/_c/remote/v1/status", "", 200)
	want("a role with the scope", fresh(author2), "POST", "/api/_c/remote/v1/restart", "", 403)
	want("its limited token", token(author2, "remote:read"), "GET", "/api/_c/remote/v1/status", "", 200)
	want("its token without it", token(author2, "posts:own"), "GET", "/api/_c/remote/v1/status", "", 403)
	want("a page's settings", fresh(editor), "GET", "/api/_c/settings/v1", "", 403)
	want("a page's settings", token(editor, "settings"), "GET", "/api/_c/settings/v1", "", 403)

	// what's offered
	var list struct{ Scopes []scopesv1.Scope }
	offered := func(u *core.Record) (names []string) {
		_, body := call(fresh(u), "GET", "/api/_c/api-tokens/v1/scopes", "")
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatal(err)
		}
		for _, s := range list.Scopes {
			if strings.HasPrefix(s.Name, "posts:") {
				names = append(names, s.Name)
			}
		}
		return names
	}
	if got := offered(super); !slices.Equal(got, []string{"posts:all", "posts:own", "posts:publish"}) {
		t.Errorf("a superuser is offered %v", got)
	}
	if got := offered(plain); slices.Contains(got, "posts:all") || slices.Contains(got, "posts:own") {
		t.Errorf("someone without a role is offered %v", got)
	}

	// which tools a limited connection can use
	for _, c := range []struct {
		scope, method, path string
		yes                 bool
	}{
		{"posts:own", "POST", "/api/collections/{collection}/records", true},
		{"posts:all", "POST", "/api/collections/{collection}/records", false},
		{"posts:all", "PATCH", "/api/collections/{collection}/records/{id}", true},
		{"posts:own", "DELETE", "/api/collections/{collection}/records/{id}", false},
		{"posts:own", "GET", "/api/settings", false},
	} {
		if got := tokens.Reaches([]string{c.scope}, c.method, c.path); got != c.yes {
			t.Errorf("%s reaches %s %s: %v", c.scope, c.method, c.path, got)
		}
	}

	// the limit is nowhere it can be seen or saved
	u, _ := app.FindRecordById("users", editor.Id)
	extkit.LimitAuth(u, []string{"x"})
	u.WithCustomData(true)
	if b, _ := json.Marshal(u); strings.Contains(string(b), "Scopes") {
		t.Errorf("%s", b)
	}
	if scopes, limited := extkit.AuthLimit(u.Clone()); !limited || len(scopes) != 1 {
		t.Error("a copy of the record lost its limit")
	}
}
