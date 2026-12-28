package roles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/roles"
)

// A role taken from an account stays away, however long ago whatever saves the account next has loaded it.
func TestRemovedRoleStaysAway(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	// in the middle of a save, between loading the account and writing it, a superuser changes its roles
	var meanwhile []string
	s.app.OnRecordUpdate("staff").BindFunc(func(e *core.RecordEvent) error {
		if meanwhile != nil {
			names := meanwhile
			meanwhile = nil
			s.ok(s.roles.Assign(s.app, s.fresh(e.Record), names))
		}
		return e.Next()
	})
	verify, err := s.account("staff", "v@example.com", "admin", "editor").NewVerificationToken()
	s.ok(err)
	reset, err := s.account("staff", "r@example.com", "admin", "editor").NewPasswordResetToken()
	s.ok(err)
	p := s.account("staff", "p@example.com", "admin", "editor")
	for _, c := range []struct{ email, method, path, body string }{
		{"p@example.com", "PATCH", "records/" + p.Id, `{"name":"New"}`},
		{"v@example.com", "POST", "confirm-verification", `{"token":"` + verify + `"}`},
		{"r@example.com", "POST", "confirm-password-reset", `{"token":"` + reset + `","password":"password456","passwordConfirm":"password456"}`},
	} {
		meanwhile = []string{"editor"}
		if code, body := s.do(p, c.method, "/api/collections/staff/"+c.path, jsonType, c.body); code >= 300 {
			t.Fatalf("%s: %d %s", c.path, code, body)
		}
		r, err := s.app.FindAuthRecordByEmail("staff", c.email)
		s.ok(err)
		if s.has(r, "editor"); meanwhile != nil {
			t.Errorf("%s saved nothing", c.path)
		}
	}
	if r := s.fresh(p); r.GetString("name") != "New" {
		t.Errorf("the change itself is lost: %v", r)
	}

	// code that keeps an account, in and out of a transaction, and after a save that failed
	old := func() *core.Record { return s.fresh(p) }
	kept := old()
	s.ok(s.roles.Assign(s.app, old(), []string{"publisher"}))
	kept.Set("name", "Kept")
	refuse := true
	s.app.OnRecordUpdateExecute("staff").Bind(&hook.Handler[*core.RecordEvent]{Priority: 2000, Func: func(e *core.RecordEvent) error { // the write itself
		if refuse && e.Record == kept {
			return errors.New("refused")
		}
		return e.Next()
	}})
	if err := s.app.Save(kept); err == nil {
		t.Fatal("not refused")
	}
	s.ok(s.roles.Assign(s.app, old(), []string{"admin"}))
	refuse = false
	s.save(kept)
	s.has(p, "admin")
	kept = old()
	s.ok(s.roles.Assign(s.app, old(), nil))
	s.ok(s.app.RunInTransaction(func(tx core.App) error { return tx.Save(kept) }))
	s.has(p)
	if got := kept.GetStringSlice("roles"); len(got) != 0 {
		t.Errorf("the saved record still has %q", got)
	}

	// the other fields are written as ever, and Assign gives what it's asked for, also to an account loaded long ago
	kept = old()
	other := old()
	other.Set("name", "Other")
	s.save(other)
	s.save(kept)
	if got := old().GetString("name"); got != "Kept" {
		t.Errorf("a full save wrote %q", got)
	}
	s.ok(s.roles.Assign(s.app, p, []string{"editor"}))
	s.ok(s.roles.Assign(s.app, old(), nil))
	s.ok(s.roles.Assign(s.app, p, []string{"editor"}))
	s.has(p, "editor")
	s.ok(s.roles.Assign(s.app, old(), nil))
	s.ok(s.app.RunInTransaction(func(tx core.App) error { return s.roles.Assign(tx, p, []string{"editor"}) }))
	s.has(p, "editor")

	// one object saved again and again, with changes of others in between: it changes roles only when it's told to
	kept = old()
	for _, names := range [][]string{{"admin"}, {"publisher"}, nil, {"editor"}} {
		s.ok(s.roles.Assign(s.app, old(), names))
		s.save(kept)
		s.has(p, names...)
	}
	s.ok(s.roles.Assign(s.app, kept, []string{"admin"}))
	s.ok(s.roles.Assign(s.app, old(), nil))
	s.save(kept)
	s.has(p)
	// a change that was undone with its transaction is still to be made
	kept.Set("roles", []string{s.roleID("editor")})
	if err := s.app.RunInTransaction(func(tx core.App) error { return errors.Join(tx.Save(kept), errors.New("undone")) }); err == nil {
		t.Fatal("not undone")
	}
	s.has(p)
	s.save(kept)
	s.has(p, "editor")

	// a hook that changes roles still does
	s.app.OnRecordUpdateExecute("staff").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("name") == "Promote me" {
			e.Record.Set("roles+", s.roleID("admin"))
		}
		return e.Next()
	})
	r := old()
	r.Set("name", "Promote me")
	s.save(r)
	s.has(p, "admin", "editor")
}

// The same as a race: an account that keeps saving itself, over a few connections, while a superuser takes its role away.
func TestRemovedRoleRace(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	server := httptest.NewServer(s.handler)
	defer server.Close()
	const workers, rounds = 4, 30
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{MaxConnsPerHost: workers + 1, MaxIdleConnsPerHost: workers + 1}}
	defer client.CloseIdleConnections()
	me := s.account("staff", "me@example.com")
	mine, err := me.NewAuthToken()
	s.ok(err)
	supers, err := s.superuser().NewAuthToken()
	s.ok(err)
	patch := func(token, body string) error {
		req, err := http.NewRequest("PATCH", server.URL+"/api/collections/staff/records/"+me.Id, strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", token)
		req.Header.Set("Content-Type", jsonType)
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		var any map[string]any
		if err := json.NewDecoder(res.Body).Decode(&any); err != nil || res.StatusCode != 200 {
			return fmt.Errorf("%d %v %v", res.StatusCode, any, err)
		}
		return nil
	}
	admin, undone := s.roleID("admin"), 0
	for round := range rounds {
		s.ok(s.roles.Assign(s.app, s.fresh(me), []string{"admin"}))
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for w := range workers {
			wg.Go(func() {
				for i := range 6 {
					if err := patch(mine, fmt.Sprintf(`{"name":"%d %d %d"}`, round, w, i)); err != nil {
						errs <- err
						return
					}
				}
			})
		}
		time.Sleep(time.Duration(round%5) * time.Millisecond)
		err := patch(supers, `{"roles-":"`+admin+`"}`)
		wg.Wait()
		close(errs)
		s.ok(err)
		for err := range errs {
			t.Fatal(err)
		}
		if len(s.fresh(me).GetStringSlice("roles")) != 0 {
			undone++
		}
	}
	if undone > 0 {
		t.Errorf("%d of %d removals were undone", undone, rounds)
	}
}

// While Roles is off anyone who may change collections can show the field. Back on, it's hidden again before the app
// serves, and even shown nobody gives themselves a role with it.
func TestShownField(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	start := func(exts ...extkit.Extension) *core.BaseApp {
		t.Helper()
		app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
		_, err := extkit.Setup(app, exts, nil, nil)
		if err == nil {
			err = app.Bootstrap()
		}
		if err == nil {
			err = app.RunAllMigrations()
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { closeApp(app) })
		return app
	}
	hidden := func(app core.App, collection, field string) bool {
		c, err := app.FindCollectionByNameOrId(collection)
		if err != nil {
			t.Fatal(err)
		}
		return c.Fields.GetByName(field).GetHidden()
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	on := start(roles.New())
	for _, name := range []string{"staff", "clients"} {
		c := core.NewAuthCollection(name)
		c.CreateRule, c.UpdateRule = types.Pointer(""), types.Pointer("id = @request.auth.id")
		c.Fields.GetByName("password").(*core.PasswordField).Cost = 4
		must(on.Save(c))
	}
	more := setup
	more.Collections = []string{"staff", "clients"}
	must(rolesv1.Contract.Must(on).Define(on, more))
	closeApp(on)

	off := start()
	for _, name := range []string{"staff", "clients"} {
		c, err := off.FindCollectionByNameOrId(name)
		must(err)
		f := c.Fields.GetByName("roles")
		f.SetHidden(false)
		if name == "clients" {
			f.SetName("jobs") // under another name, for the app's own rules
		}
		must(off.Save(c))
	}
	closeApp(off)

	on = start(roles.New())
	if hidden(on, "staff", "roles") || hidden(on, "clients", "jobs") {
		t.Fatal("hidden too early for what this test wants to see")
	}
	admin, err := on.FindFirstRecordByData(roles.RolesCollection, "name", "admin")
	must(err)
	r, err := apis.NewRouter(on)
	must(err)
	h, err := r.BuildMux()
	must(err)
	do := func(as *core.Record, method, path, body string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", jsonType)
		if as != nil {
			token, err := as.NewAuthToken()
			must(err)
			req.Header.Set("Authorization", token)
		}
		rec := httptest.NewRecorder()
		if h.ServeHTTP(rec, req); rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	try := func() {
		t.Helper()
		for name, field := range map[string]string{"staff": "roles", "clients": "jobs"} {
			base := "/api/collections/" + name + "/records"
			for i, key := range []string{field, field + "+", "+" + field} {
				email := fmt.Sprintf("%s%d%d@example.com", name, i, time.Now().UnixNano())
				do(nil, "POST", base, `{"`+key+`":["`+admin.Id+`"],"email":"`+email+`","password":"password123","passwordConfirm":"password123"}`)
				me, err := on.FindAuthRecordByEmail(name, email)
				must(err)
				if got := me.GetStringSlice(field); len(got) != 0 {
					t.Fatalf("signing up with %s in %s gave %q", key, name, got)
				}
				do(me, "PATCH", base+"/"+me.Id, `{"`+key+`":["`+admin.Id+`"]}`)
				if me, err = on.FindRecordById(name, me.Id); err != nil || len(me.GetStringSlice(field)) != 0 {
					t.Fatalf("a change with %s in %s: %v %v", key, name, me, err)
				}
			}
		}
	}
	try()

	must(on.OnServe().Trigger(&core.ServeEvent{App: on, Router: r, Server: &http.Server{}}, func(*core.ServeEvent) error { return nil }))
	if !hidden(on, "staff", "roles") || !hidden(on, "clients", "jobs") {
		t.Error("still shown after the start")
	}

	// an import doesn't show it either
	c, err := on.FindCollectionByNameOrId("staff")
	must(err)
	c.Fields.GetByName("roles").SetHidden(false)
	raw, err := json.Marshal([]any{c})
	must(err)
	must(on.ImportCollectionsByMarshaledJSON(raw, false))
	if !hidden(on, "staff", "roles") {
		t.Error("shown by an import")
	}
	try()

	// the app's own hook may give a new account a role
	on.OnRecordCreateRequest("staff").BindFunc(func(e *core.RecordRequestEvent) error {
		e.Record.Set("roles", []string{admin.Id})
		return e.Next()
	})
	do(nil, "POST", "/api/collections/staff/records", `{"email":"hook@example.com","password":"password123","passwordConfirm":"password123"}`)
	me, err := on.FindAuthRecordByEmail("staff", "hook@example.com")
	must(err)
	if names, err := rolesv1.Contract.Must(on).Names(on, me); err != nil || len(names) != 1 {
		t.Errorf("the hook's role: %q %v", names, err)
	}
}

// Every name CheckName takes can be kept.
func TestNamesFit(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i, name := range []string{"api_tokens:verify", "a_b_c:d_e_f", strings.Repeat("a", scopesv1.NameMax)} {
		s.ok(scopesv1.CheckName(name))
		s.ok(s.roles.Define(s.app, rolesv1.Setup{Roles: []rolesv1.Role{{Name: fmt.Sprint("r", i), Scopes: []string{name}}}}))
	}
}
