package roles_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/auth"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	"golang.org/x/oauth2"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/conformance"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
)

func TestConformance(t *testing.T) {
	conformance.Run(t, func() extkit.Extension { return roles.New() })
}

// site is an app with staff who can have roles.
type site struct {
	t       *testing.T
	app     *tests.TestApp
	roles   rolesv1.Roles
	handler http.Handler
}

var setup = rolesv1.Setup{
	Roles: []rolesv1.Role{{Name: "admin", Label: "Admin", Scopes: []string{"posts", "posts:publish", "pages"}},
		{Name: "editor", Label: "Editor", Scopes: []string{"posts"}}, {Name: "publisher", Scopes: []string{"posts:publish"}}},
	Collections: []string{"staff"},
}

func newSite(t *testing.T) *site {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	app.Settings().Batch.Enabled, app.Settings().Batch.MaxRequests, app.Settings().Batch.Timeout = true, 10, 10
	s := &site{t: t, app: app}
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New(), roles.New()}, nil, nil); err != nil {
		t.Fatal(err)
	}
	s.roles = rolesv1.Contract.Must(app)
	staff := core.NewAuthCollection("staff")
	staff.Fields.Add(&core.TextField{Name: "name"})
	staff.Fields.GetByName("email").(*core.EmailField).Required = false
	staff.Fields.GetByName("password").(*core.PasswordField).Cost = 4 // bcrypt's lowest: the tests make many accounts
	// as open as it gets: anyone signs up, reads and edits
	staff.ListRule, staff.ViewRule, staff.CreateRule, staff.UpdateRule = types.Pointer(""), types.Pointer(""), types.Pointer(""), types.Pointer("")
	s.save(staff)
	s.ok(s.roles.Define(app, setup))
	r, err := apis.NewRouter(app)
	s.ok(err)
	s.handler, err = r.BuildMux()
	s.ok(err)
	return s
}

func (s *site) ok(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) save(m core.Model) {
	s.t.Helper()
	s.ok(s.app.Save(m))
}

// account is a new one, in staff unless told otherwise.
func (s *site) account(collection, email string, roles ...string) *core.Record {
	s.t.Helper()
	c, err := s.app.FindCollectionByNameOrId(collection)
	s.ok(err)
	r := core.NewRecord(c)
	r.SetEmail(email)
	r.SetPassword("password123")
	s.save(r)
	if len(roles) > 0 {
		s.ok(s.roles.Assign(s.app, r, roles))
	}
	return r
}

// fresh is a record as the next request sees it.
func (s *site) fresh(r *core.Record) *core.Record {
	s.t.Helper()
	r, err := s.app.FindRecordById(r.Collection(), r.Id)
	s.ok(err)
	return r
}

func (s *site) has(r *core.Record, want ...string) {
	s.t.Helper()
	got, err := s.roles.Names(s.app, s.fresh(r))
	s.ok(err)
	if !slices.Equal(got, want) {
		s.t.Errorf("roles %q, want %q", got, want)
	}
}

// can checks what an account may do, by its roles.
func (s *site) can(r *core.Record, scope string, want bool) {
	s.t.Helper()
	got, err := scopesv1.Can(s.app, s.fresh(r), scope)
	s.ok(err)
	if got != want {
		s.t.Errorf("Can(%q) = %v", scope, got)
	}
}

func (s *site) do(as *core.Record, method, path, contentType, body string) (int, string) {
	s.t.Helper()
	if as == nil {
		return s.doWith("", method, path, contentType, body)
	}
	token, err := as.NewAuthToken()
	s.ok(err)
	return s.doWith(token, method, path, contentType, body)
}

func (s *site) doWith(authorization, method, path, contentType, body string) (int, string) {
	s.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	b, err := io.ReadAll(rec.Body)
	s.ok(err)
	return rec.Code, string(b)
}

const jsonType = "application/json"

func (s *site) roleID(name string) string {
	s.t.Helper()
	r, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", name)
	s.ok(err)
	return r.Id
}

func (s *site) superuser() *core.Record {
	s.t.Helper()
	all, err := s.app.FindAllRecords(core.CollectionNameSuperusers)
	s.ok(err)
	return all[0]
}

func TestCan(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	both, none := s.account("staff", "both@example.com", "editor", "publisher"), s.account("staff", "none@example.com")
	s.has(both, "editor", "publisher")
	s.has(none)
	role, err := s.app.FindRecordById(roles.RolesCollection, s.roleID("publisher"))
	s.ok(err)
	role.Set("label", "")
	s.ok(s.app.Save(role))
	if got, err := s.roles.Labels(s.app, s.fresh(both)); err != nil || !slices.Equal(got, []string{"Editor", "publisher"}) {
		t.Errorf("labels %q %v, want the name of a role without one", got, err)
	}
	if got, err := s.roles.Labels(s.app, nil); len(got) != 0 || err != nil {
		t.Errorf("nil: %v %v", got, err)
	}
	s.can(both, "posts", true)
	s.can(both, "posts:publish", true)
	for _, p := range []string{"pages", "", "Posts", "posts:", "post", "posts%", "nope", s.roleID("editor"), "editor"} {
		s.can(both, p, false)
	}
	s.can(none, "posts", false)
	s.can(s.superuser(), "posts", true)
	s.can(s.superuser(), "anything", true)
	if names, err := s.roles.Names(s.app, nil); len(names) != 0 || err != nil {
		t.Errorf("nil: %v %v", names, err)
	}
	s.can(s.account("clients", "client@example.com"), "posts", false) // roles aren't on

	// a field of the app's own called roles, which people may be able to change, gives nothing
	own := core.NewAuthCollection("own")
	own.Fields.Add(&core.JSONField{Name: "roles"})
	s.save(own)
	r := s.account("own", "own@example.com")
	r.Set("roles", []string{s.roleID("admin")})
	s.save(r)
	s.can(r, "posts", false)
	s.has(r)
	if err := s.roles.Assign(s.app, r, []string{"admin"}); err == nil {
		t.Error("assigned a role to an account that can't have one")
	}
	if err := s.roles.Define(s.app, rolesv1.Setup{Collections: []string{"own"}}); err == nil || !strings.Contains(err.Error(), "of its own") {
		t.Errorf("turned roles on over the app's own field: %v", err)
	}
}

func TestAssign(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	r := s.account("staff", "a@example.com", "editor")
	if err := s.roles.Assign(s.app, r, []string{"admin", "nope"}); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an unknown role: %v", err)
	}
	s.has(r, "editor")
	s.ok(s.roles.Assign(s.app, r, []string{"admin"}))
	s.has(r, "admin")
	s.ok(s.roles.Assign(s.app, r, nil))
	s.has(r)
	for _, bad := range []*core.Record{nil, s.superuser()} {
		if err := s.roles.Assign(s.app, bad, []string{"admin"}); err == nil {
			t.Error("assigned a role to nobody or a superuser")
		}
	}
}

// Nobody but a superuser gives an account a role, whatever they may otherwise change about it.
func TestOnlySuperusersAssign(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	admin := s.roleID("admin")
	staff, err := s.app.FindCollectionByNameOrId("staff")
	s.ok(err)
	staff.ManageRule = types.Pointer(`@request.auth.name = "manager"`)
	s.save(staff)
	me, manager, other := s.account("staff", "me@example.com"), s.account("staff", "manager@example.com"), s.account("staff", "other@example.com", "editor")
	manager.Set("name", "manager")
	s.save(manager)

	form := func(fields ...string) (contentType, body string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		for i := 0; i < len(fields); i += 2 {
			_ = w.WriteField(fields[i], fields[i+1])
		}
		w.Close()
		return w.FormDataContentType(), b.String()
	}
	quoted := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	type body struct{ name, contentType, text string }
	bodies := func(more map[string]any) (out []body) {
		for _, key := range []string{"roles", "roles+", "+roles", "roles-"} {
			for how, v := range map[string]any{"list": []string{admin}, "text": admin, "none": []string{}} {
				data := map[string]any{key: v}
				fields := []string{key, admin}
				values := url.Values{key: {admin}}
				for k, v := range more {
					data[k] = v
					fields = append(fields, k, v.(string))
					values.Set(k, v.(string))
				}
				out = append(out, body{key + " json " + how, jsonType, quoted(data)})
				if how != "text" {
					continue
				}
				ct, text := form(fields...)
				out = append(out, body{key + " multipart", ct, text})
				ct, text = form("@jsonPayload", quoted(data))
				out = append(out, body{key + " @jsonPayload", ct, text}, body{key + " urlencoded", "application/x-www-form-urlencoded", values.Encode()})
			}
		}
		return out
	}

	upserts := 0
	for _, as := range []*core.Record{nil, me, manager} {
		who := "guest"
		if as != nil {
			who = as.Email()
		}
		for _, target := range []*core.Record{me, other} {
			before, err := s.roles.Names(s.app, s.fresh(target))
			s.ok(err)
			for i, b := range bodies(map[string]any{"name": "x"}) {
				if target == me {
					b.text = strings.Replace(b.text, `"x"`, `"manager's friend"`, 1)
				}
				path := "/api/collections/staff/records/" + target.Id
				if code, res := s.do(as, "PATCH", path, b.contentType, b.text); code != 200 || strings.Contains(res, "roles") {
					t.Fatalf("%s updates with %s: %d %s", who, b.name, code, res)
				}
				if got, _ := s.roles.Names(s.app, s.fresh(target)); !slices.Equal(got, before) {
					t.Fatalf("%s set roles %q with %s (%d)", who, got, b.name, i)
				}
			}
		}
		for i, b := range bodies(map[string]any{"password": "password123", "passwordConfirm": "password123"}) {
			code, res := s.do(as, "POST", "/api/collections/staff/records", b.contentType, b.text)
			var made struct{ Id string }
			_ = json.Unmarshal([]byte(res), &made)
			if code != 200 || strings.Contains(res, "roles") {
				t.Fatalf("%s creates with %s: %d %s", who, b.name, code, res)
			}
			r, err := s.app.FindRecordById("staff", made.Id)
			s.ok(err)
			if got, _ := s.roles.Names(s.app, r); len(got) != 0 {
				t.Fatalf("%s made an account with roles %q with %s (%d)", who, got, b.name, i)
			}
		}

		// batch: create, update and upsert (both ways), as JSON and as a form
		for _, key := range []string{"roles", "roles+", "+roles"} {
			upserts++
			id := fmt.Sprintf("upserted%07d", upserts)
			account := map[string]any{key: []string{admin}, "password": "password123", "passwordConfirm": "password123"}
			withID := map[string]any{"id": id, key: []string{admin}, "password": "password123", "passwordConfirm": "password123"}
			payload := quoted(map[string]any{"requests": []any{
				map[string]any{"method": "POST", "url": "/api/collections/staff/records", "body": account},
				map[string]any{"method": "PATCH", "url": "/api/collections/staff/records/" + me.Id, "body": map[string]any{key: []string{admin}}},
				map[string]any{"method": "PUT", "url": "/api/collections/staff/records", "body": withID},
				map[string]any{"method": "PUT", "url": "/api/collections/staff/records", "body": map[string]any{"id": id, key: []string{admin}}},
			}})
			ct, text := form("@jsonPayload", payload)
			for i, b := range []body{{"json", jsonType, payload}, {"form", ct, text}} {
				if i == 1 { // the second time everything is there already
					b.text = strings.ReplaceAll(b.text, id, "w"+id[1:])
				}
				if code, res := s.do(as, "POST", "/api/batch", b.contentType, b.text); code != 200 || strings.Contains(res, admin) {
					t.Fatalf("%s's batch with %s as %s: %d %s", who, key, b.name, code, res)
				}
			}
		}
	}
	all, err := s.app.FindAllRecords("staff")
	s.ok(err)
	if len(all) < 60 {
		t.Fatalf("only %d accounts were made", len(all))
	}
	for _, r := range all {
		if r.Id == other.Id {
			s.has(r, "editor")
		} else if got := r.GetStringSlice("roles"); len(got) != 0 {
			t.Errorf("%s %s has roles %q", r.Id, r.Email(), got)
		}
	}

	// superusers do, with all of them
	super := s.superuser()
	path := "/api/collections/staff/records/" + me.Id
	for _, c := range []struct {
		body string
		want []string
	}{{`{"roles":["` + admin + `"]}`, []string{"admin"}}, {`{"roles+":["` + s.roleID("editor") + `"]}`, []string{"admin", "editor"}}, {`{"roles-":"` + admin + `"}`, []string{"editor"}}} {
		if code, res := s.do(super, "PATCH", path, jsonType, c.body); code != 200 || !strings.Contains(res, `"roles":[`) {
			t.Fatalf("a superuser: %d %s", code, res)
		}
		s.has(me, c.want...)
	}
}

type provider struct{ auth.BaseProvider }

func (provider) FetchToken(string, ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
	return &oauth2.Token{AccessToken: "x"}, nil
}
func (provider) FetchAuthUser(*oauth2.Token) (*auth.AuthUser, error) {
	return &auth.AuthUser{Id: "oauth-id", Email: "signup@example.com", Name: "admin", RawUser: map[string]any{}}, nil
}

// Signing up with OAuth2 gives no roles: not from createData, and not from a mapped field.
func TestOAuth2SignUp(t *testing.T) {
	auth.Providers["rolestest"] = func() auth.Provider { return &provider{} }
	t.Cleanup(func() { delete(auth.Providers, "rolestest") })
	for _, key := range []string{"roles", "roles+", "+roles", "mapped"} {
		s := newSite(t)
		staff, err := s.app.FindCollectionByNameOrId("staff")
		s.ok(err)
		staff.OAuth2.Enabled = true
		staff.OAuth2.Providers = []core.OAuth2ProviderConfig{{Name: "rolestest", ClientId: "a", ClientSecret: "b"}}
		if key == "mapped" {
			staff.OAuth2.MappedFields.Name = "roles"
		}
		if err := s.app.Save(staff); err != nil {
			if key == "mapped" {
				continue // PocketBase doesn't take the field
			}
			t.Fatal(err)
		}
		data := map[string]any{key: []string{s.roleID("admin")}, "name": "New"}
		if key == "mapped" {
			data = map[string]any{}
		}
		body, _ := json.Marshal(map[string]any{"provider": "rolestest", "code": "1", "redirectURL": "https://example.com", "createData": data})
		code, res := s.do(nil, "POST", "/api/collections/staff/auth-with-oauth2", jsonType, string(body))
		if code != 200 || strings.Contains(res, s.roleID("admin")) {
			t.Fatalf("%s: %d %s", key, code, res)
		}
		r, err := s.app.FindAuthRecordByEmail("staff", "signup@example.com")
		s.ok(err)
		s.has(r)
	}
}

// Nobody but a superuser reads who has which roles: not the account itself, and not by filtering or sorting.
func TestOnlySuperusersRead(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	me, other := s.account("staff", "me@example.com"), s.account("staff", "other@example.com", "admin")
	admin := s.roleID("admin")
	notes := core.NewBaseCollection("notes")
	notes.Fields.Add(&core.RelationField{Name: "author", CollectionId: other.Collection().Id, MaxSelect: 1})
	notes.ListRule, notes.ViewRule = types.Pointer(""), types.Pointer("")
	s.save(notes)
	n := core.NewRecord(notes)
	n.Set("author", other.Id)
	s.save(n)

	for _, as := range []*core.Record{nil, me, other} {
		for _, path := range []string{
			"/api/collections/staff/records", "/api/collections/staff/records/" + other.Id,
			"/api/collections/staff/records?fields=*,roles,expand.roles.name&expand=roles",
			"/api/collections/staff/records/" + other.Id + "?expand=roles",
			"/api/collections/notes/records?expand=author,author.roles",
		} {
			if code, res := s.do(as, "GET", path, "", ""); code != 200 || strings.Contains(res, admin) || strings.Contains(res, `"roles"`) {
				t.Errorf("%s: %d %s", path, code, res)
			}
		}
		for _, path := range []string{
			"/api/collections/staff/records?filter=" + url.QueryEscape("roles.name ?= 'admin'"),
			"/api/collections/staff/records?filter=" + url.QueryEscape("roles ?= '"+admin+"'"),
			"/api/collections/staff/records?filter=" + url.QueryEscape("roles:length > 0"),
			"/api/collections/staff/records?sort=roles.name", "/api/collections/staff/records?sort=roles",
			"/api/collections/notes/records?filter=" + url.QueryEscape("author.roles.name ?= 'admin'"),
			"/api/collections/notes/records?sort=author.roles",
		} {
			if code, res := s.do(as, "GET", path, "", ""); code != 400 {
				t.Errorf("%s: %d %s", path, code, res)
			}
		}
		for _, c := range []string{roles.RolesCollection} {
			if code, res := s.do(as, "GET", "/api/collections/"+c+"/records", "", ""); code != 403 {
				t.Errorf("%s: %d %s", c, code, res)
			}
			if code, res := s.do(as, "POST", "/api/collections/"+c+"/records", jsonType, `{"name":"x"}`); code != 403 {
				t.Errorf("%s: %d %s", c, code, res)
			}
		}
	}
	for _, path := range []string{"auth-refresh", "auth-with-password"} {
		code, res := s.do(other, "POST", "/api/collections/staff/"+path+"?expand=roles", jsonType, `{"identity":"other@example.com","password":"password123"}`)
		if code != 200 || strings.Contains(res, `"roles"`) {
			t.Errorf("%s: %d %s", path, code, res)
		}
	}
	if code, res := s.do(s.superuser(), "GET", "/api/collections/staff/records?expand=roles&filter="+url.QueryEscape("roles.name ?= 'admin'"), "", ""); code != 200 || !strings.Contains(res, `"name":"admin"`) || strings.Contains(res, me.Id) {
		t.Errorf("a superuser: %d %s", code, res)
	}
}

// The rules an app writes, in every place a collection takes one.
func TestRules(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	posts := core.NewBaseCollection("posts")
	posts.Fields.Add(&core.TextField{Name: "title"}, &core.BoolField{Name: "published"})
	has := func(p string) string { return `@request.auth.scopes ?= "` + p + `"` }
	edit := types.Pointer(`@request.auth.collectionName = "staff" && ` + has("posts"))
	posts.ListRule, posts.ViewRule, posts.CreateRule, posts.DeleteRule = edit, edit, edit, edit
	posts.UpdateRule = types.Pointer(has("posts") + ` && ((published = false && @request.body.published:changed = false) || ` + has("posts:publish") + `)`)
	s.save(posts)
	add := func(published bool) *core.Record {
		r := core.NewRecord(posts)
		r.Set("published", published)
		s.save(r)
		return r
	}
	draft, live := add(false), add(true)
	const records = "/api/collections/posts/records"
	check := func(name string, as *core.Record, edits bool) {
		t.Helper()
		found := strings.Contains(second(s.do(as, "GET", records, "", "")), draft.Id)
		view := first(s.do(as, "GET", records+"/"+draft.Id, "", "")) == 200
		create := first(s.do(as, "POST", records, jsonType, `{"title":"x"}`)) == 200
		update := first(s.do(as, "PATCH", records+"/"+draft.Id, jsonType, `{"title":"x"}`)) == 200
		del := first(s.do(as, "DELETE", records+"/"+add(false).Id, "", "")) == 204
		if found != edits || view != edits || create != edits || update != edits || del != edits {
			t.Errorf("%s: list %v, view %v, create %v, update %v, delete %v; want %v", name, found, view, create, update, del, edits)
		}
	}
	publish := func(as *core.Record) int {
		return first(s.do(as, "PATCH", records+"/"+add(false).Id, jsonType, `{"published":true}`))
	}
	touchLive := func(as *core.Record) int {
		return first(s.do(as, "PATCH", records+"/"+live.Id, jsonType, `{"title":"y"}`))
	}

	editor, both, none := s.account("staff", "e@example.com", "editor"), s.account("staff", "b@example.com", "editor", "publisher"), s.account("staff", "n@example.com")
	publisher, client := s.account("staff", "p@example.com", "publisher"), s.account("clients", "c@example.com")
	check("guest", nil, false)
	check("editor", editor, true)
	check("two roles", both, true)
	check("no role", none, false)
	check("another scope", publisher, false)
	check("a collection without roles", client, false)
	check("superuser", s.superuser(), true)
	if a, b, c := publish(editor), publish(both), publish(publisher); a != 404 || b != 200 || c != 404 {
		t.Errorf("publish: %d %d %d", a, b, c)
	}
	if a, b := touchLive(editor), touchLive(both); a != 404 || b != 200 {
		t.Errorf("edit a published one: %d %d", a, b)
	}

	// each change counts from the next request
	s.ok(s.roles.Assign(s.app, none, []string{"publisher", "admin"}))
	check("just given a role", none, true)
	s.ok(s.roles.Assign(s.app, none, nil))
	check("role taken away", none, false)

	role, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
	s.ok(err)
	with := role.GetStringSlice("scopes")
	role.Set("scopes", nil)
	s.save(role)
	check("the role lost the scope", editor, false)
	s.can(editor, "posts", false)
	s.has(editor, "editor")
	role.Set("scopes", with)
	s.save(role)
	check("and got it back", editor, true)

	s.ok(s.app.Delete(role))
	check("the role was deleted", editor, false)
	s.can(editor, "posts", false)
	s.has(editor)
	s.has(both, "publisher")

	admin := s.account("staff", "a@example.com", "admin")
	check("admin", admin, true)
	role, err = s.app.FindFirstRecordByData(roles.RolesCollection, "name", "admin")
	s.ok(err)
	role.Set("scopes", []string{"pages"})
	s.save(role)
	check("the role has another scope", admin, false)
	s.can(admin, "posts", false)
	s.can(admin, "pages", true)
}

func TestTwoScopesInARule(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	accounts := []*core.Record{s.account("staff", "a@example.com", "admin"), s.account("staff", "b@example.com", "editor", "publisher"),
		s.account("staff", "e@example.com", "editor"), s.account("staff", "p@example.com", "publisher"), s.account("staff", "n@example.com")}
	const path = `@request.auth.scopes`
	for i, c := range []struct {
		rule string
		want []bool // admin, both roles, editor, publisher, no role
	}{
		{path + ` ?= "posts" || ` + path + ` ?= "posts:publish"`, []bool{true, true, true, true, false}},
		{path + ` ?= "posts" && ` + path + ` ?= "posts:publish"`, []bool{true, true, false, false, false}},
	} {
		things := core.NewBaseCollection(fmt.Sprintf("things%d", i))
		things.ListRule = types.Pointer(c.rule)
		s.save(things)
		s.save(core.NewRecord(things))
		for j, account := range accounts {
			_, body := s.do(account, "GET", "/api/collections/"+things.Name+"/records", "", "")
			if got := strings.Contains(body, `"totalItems":1`); got != c.want[j] {
				t.Errorf("%s for %s: %v", c.rule, account.Email(), got)
			}
		}
	}
}

func first(code int, _ string) int     { return code }
func second(_ int, body string) string { return body }

func TestDefine(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	// what a superuser changed stays
	role, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
	s.ok(err)
	role.Load(map[string]any{"label": "Redakteur", "description": "Mine", "scopes": nil})
	s.save(role)
	staff := func() string {
		c, err := s.app.FindCollectionByNameOrId("staff")
		s.ok(err)
		b, _ := json.Marshal(c)
		return string(b)
	}
	before := staff()
	more := setup
	more.Roles = append(slices.Clone(setup.Roles), rolesv1.Role{Name: "photographer", Scopes: []string{"media", "posts"}})
	s.ok(s.roles.Define(s.app, more))
	s.ok(s.roles.Define(s.app, more))
	if staff() != before {
		t.Error("the collection changed the second time")
	}
	role, err = s.app.FindFirstRecordByData(roles.RolesCollection, "name", "editor")
	s.ok(err)
	if role.GetString("label") != "Redakteur" || role.GetString("description") != "Mine" || len(role.GetStringSlice("scopes")) != 0 {
		t.Errorf("the role was overwritten: %v", role)
	}
	s.can(s.account("staff", "ph@example.com", "photographer"), "media", true) // nothing declares it yet

	// a bad setup adds nothing
	half := rolesv1.Role{Name: "half", Scopes: []string{"half"}}
	for want, bad := range map[string]rolesv1.Setup{
		`"Bad Name"`:           {Roles: []rolesv1.Role{half, {Name: "r", Scopes: []string{"Bad Name"}}}},
		`no scope "nope@all"`:  {Roles: []rolesv1.Role{half, {Name: "r", Scopes: []string{"nope@all"}}}},
		`the role "Bad Role"`:  {Roles: []rolesv1.Role{half, {Name: "Bad Role"}}},
		`no collection "nope"`: {Roles: []rolesv1.Role{half}, Collections: []string{"nope"}},
		`demo1 can't have`:     {Roles: []rolesv1.Role{half}, Collections: []string{"demo1"}},
		`_superusers can't`:    {Roles: []rolesv1.Role{half}, Collections: []string{core.CollectionNameSuperusers}},
	} {
		if err := s.roles.Define(s.app, bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := s.app.FindFirstRecordByData(roles.RolesCollection, "name", "half"); err == nil {
		t.Error("a refused setup left a role behind")
	}
	// nor does a superuser's mistake
	for _, bad := range []any{"posts", []any{1}, []string{"Bad Name"}, []string{"*"}, map[string]any{"posts": true}} {
		if role.Set("scopes", bad); s.app.Save(role) == nil {
			t.Errorf("saved the scopes %v", bad)
		}
	}
}

// The field can't be shown, which would let people give themselves roles.
func TestFieldStaysHidden(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	super := s.superuser()
	c, err := s.app.FindCollectionByNameOrId("staff")
	s.ok(err)
	c.Fields.GetByName("roles").SetHidden(false)
	b, _ := json.Marshal(map[string]any{"fields": c.Fields})
	if code, res := s.do(super, "PATCH", "/api/collections/staff", jsonType, string(b)); code != 400 || !strings.Contains(res, "must stay hidden") {
		t.Errorf("shown: %d %s", code, res)
	}
	c.Fields.GetByName("roles").SetName("jobs") // nor under another name
	if err := s.app.Save(c); err == nil {
		t.Error("shown under another name")
	}
	supers, err := s.app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	s.ok(err)
	supers.Fields.Add(&core.RelationField{Name: "roles", CollectionId: roles.RolesId, MaxSelect: 9, Hidden: true})
	if err := s.app.Save(supers); err == nil {
		t.Error("superusers got the field")
	}
	c, _ = s.app.FindCollectionByNameOrId("staff") // turning roles off is fine
	c.Fields.RemoveByName("roles")
	s.save(c)
}

// What an extension's or a contract's scope needs before a role gives it.
func TestExtensionScopes(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	scopesv1.Declare(s.app, "mail", scopesv1.Scope{Name: "mail:send", Label: "Send mail"}, scopesv1.Scope{Name: "mail:send@all", Label: "Send everyone's mail"},
		scopesv1.Scope{Name: "mail:keys", Label: "See the keys", Collections: []string{core.CollectionNameSuperusers}})
	s.ok(s.roles.Define(s.app, rolesv1.Setup{Roles: []rolesv1.Role{{Name: "mailer", Scopes: []string{"mail:send", "mail:keys"}}, {Name: "postmaster", Scopes: []string{"mail:send@all"}}}}))
	mailer, postmaster := s.account("staff", "m@example.com", "mailer"), s.account("staff", "p@example.com", "postmaster")
	s.can(mailer, "mail:send", true)
	s.can(mailer, "mail:send@all", false)
	s.can(mailer, "mail:keys", false) // for superusers alone
	s.can(postmaster, "mail:send@all", true)
	s.can(postmaster, "mail:send", true)
}

// An app that never uses roles keeps its collections as they were, and gets a system one.
func TestUnused(t *testing.T) {
	t.Parallel()
	dump := func(app core.App) map[string]string {
		all, err := app.FindAllCollections()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, c := range all {
			b, _ := json.Marshal(c)
			out[c.Name] = string(b)
		}
		return out
	}
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	before := dump(app)
	if _, err := extkit.Setup(app, []extkit.Extension{roles.New()}, nil, nil); err != nil {
		t.Fatal(err)
	}
	after := dump(app)
	for name, c := range before {
		if after[name] != c {
			t.Errorf("%s changed", name)
		}
	}
	if len(after) != len(before)+1 {
		t.Errorf("%d collections more", len(after)-len(before))
	}
}
