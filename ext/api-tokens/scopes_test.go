package apitokens

import (
	"fmt"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
)

// notes: list needs notes:read, create needs notes:write, which its rules ask for.
func newNotesApp(t *testing.T) (*tests.TestApp, *Tokens) {
	t.Helper()
	app, tk := newApp(t, Config{Collections: []string{"_superusers", "users"}})
	recs := "/api/collections/notes/records"
	declare(t, app, scopesv1.Scope{Name: "notes:read", Description: "Read notes", Paths: []string{recs}, Methods: []string{"GET"}})
	declare(t, app, scopesv1.Scope{Name: "notes:write", Description: "Change notes", Paths: []string{recs}})
	// a scope that reaches the path but carries neither notes right: the rules must stop it
	declare(t, app, scopesv1.Scope{Name: "notes:path_only", Paths: []string{recs}})
	declare(t, app, scopesv1.Scope{Name: "echo", Paths: []string{"/api/echo"}})
	// a Go guard instead of paths
	// a guard on method and path only, as Reaches can ask it
	declare(t, app, scopesv1.Scope{Name: "route", Match: func(e *core.RequestEvent) bool {
		return e.Request.Method == http.MethodGet && strings.HasPrefix(e.Request.URL.Path, "/api/route/")
	}})
	declare(t, app, scopesv1.Scope{Name: "guarded", Match: func(e *core.RequestEvent) bool {
		return e.Request.URL.Path == "/api/echo" && e.Request.URL.Query().Get("guard") == "yes"
	}})

	notes := core.NewBaseCollection("notes")
	notes.Fields.Add(&core.TextField{Name: "title"})
	notes.ListRule = types.Pointer(`@request.auth.id != "" && ` + `@request.auth.scopes ?= "notes:read"`)
	// no auth check on purpose: nobody signed out holds a scope
	notes.CreateRule = types.Pointer(`@request.auth.scopes ?= "notes:write"`)
	if err := app.Save(notes); err != nil {
		t.Fatal(err)
	}
	n := core.NewRecord(notes)
	n.Set("title", "first")
	if err := app.Save(n); err != nil {
		t.Fatal(err)
	}

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/echo", func(e *core.RequestEvent) error {
			var held []string
			for _, sc := range scopesv1.List(e.App) {
				if can, err := scopesv1.Can(e.App, e.Auth, sc.Name); err != nil {
					return err
				} else if can {
					held = append(held, sc.Name)
				}
			}
			return e.JSON(http.StatusOK, map[string]any{"held": strings.Join(held, ","), "auth": e.Auth != nil})
		})
		return se.Next()
	})
	return app, tk
}

func TestRulesAndMethods(t *testing.T) {
	app, tk := newNotesApp(t)
	user, _ := app.FindAuthRecordByEmail("users", "test@example.com")
	read, _, _ := tk.Create(user, CreateOptions{Name: "r", Scopes: []string{"notes:read"}})
	write, _, _ := tk.Create(user, CreateOptions{Name: "w", Scopes: []string{"notes:write"}})
	pathOnly, _, _ := tk.Create(user, CreateOptions{Name: "p", Scopes: []string{"notes:path_only"}})
	echo, _, _ := tk.Create(user, CreateOptions{Name: "e", Scopes: []string{"echo", "notes:read"}})
	guarded, _, _ := tk.Create(user, CreateOptions{Name: "g", Scopes: []string{"guarded"}})
	full, _, _ := tk.Create(user, CreateOptions{Name: "full"})
	jwt, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	recs := "/api/collections/notes/records"
	body := func() *strings.Reader { return strings.NewReader(`{"title":"x"}`) }
	allHeld := "deploy,echo,guarded,notes:path_only,notes:read,notes:write,route"

	factory := func(testing.TB) *tests.TestApp { return app }
	scenarios := []tests.ApiScenario{
		// rules
		{Name: "read scope lists notes", Method: http.MethodGet, URL: recs, Headers: authHeader(read),
			ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":1`}},
		{Name: "read scope can't write: its methods stop it before the rules", Method: http.MethodPost, URL: recs, Body: body(),
			Headers: authHeader(read), ExpectedStatus: 403, ExpectedContent: []string{"scopes"}},
		{Name: "write scope creates", Method: http.MethodPost, URL: recs, Body: body(), Headers: authHeader(write),
			ExpectedStatus: 200, ExpectedContent: []string{`"title":"x"`}},
		{Name: "write scope doesn't hold read: the list rule filters everything", Method: http.MethodGet, URL: recs,
			Headers: authHeader(write), ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":0`}},
		{Name: "a scope on the path without the right is stopped by the rule", Method: http.MethodPost, URL: recs, Body: body(),
			Headers: authHeader(pathOnly), ExpectedStatus: 400, ExpectedContent: []string{"Failed to create record"}},
		{Name: "a JWT holds what its account does", Method: http.MethodPost, URL: recs, Body: body(), Headers: map[string]string{"Authorization": jwt},
			ExpectedStatus: 200, ExpectedContent: []string{`"title":"x"`}},
		{Name: "an unscoped token holds what its account does", Method: http.MethodGet, URL: recs, Headers: authHeader(full),
			ExpectedStatus: 200, ExpectedContent: []string{`"title":"first"`}},
		{Name: "an old scope header does nothing", Method: http.MethodPost, URL: recs, Body: body(),
			Headers: map[string]string{"X-Token-Scope-Notes-Write": "1", "x-token-scope-notes-write": "1"}, ExpectedStatus: 400,
			ExpectedContent: []string{"Failed to create record"}},

		// what code sees
		{Name: "a scoped token sees only its own scopes", Method: http.MethodGet, URL: "/api/echo", Headers: authHeader(echo),
			ExpectedStatus: 200, ExpectedContent: []string{`"held":"echo,notes:read"`}},
		{Name: "a JWT sees what its account holds", Method: http.MethodGet, URL: "/api/echo", Headers: map[string]string{"Authorization": jwt},
			ExpectedStatus: 200, ExpectedContent: []string{`"held":"` + allHeld + `"`}},
		{Name: "anonymous sees none, even when it sends some", Method: http.MethodGet, URL: "/api/echo",
			Headers: map[string]string{"X-Token-Scope-Echo": "1"}, ExpectedStatus: 200, ExpectedContent: []string{`"held":""`, `"auth":false`}},
		{Name: "a scoped token can't add scopes by sending headers", Method: http.MethodGet, URL: "/api/echo",
			Headers:        map[string]string{"Authorization": "Bearer " + echo, "X-Token-Scope-Notes-Write": "1"},
			ExpectedStatus: 200, ExpectedContent: []string{`"held":"echo,notes:read"`}},

		// Go guard
		{Name: "a Match guard lets its token in", Method: http.MethodGet, URL: "/api/echo?guard=yes", Headers: authHeader(guarded),
			ExpectedStatus: 200, ExpectedContent: []string{`"held":"guarded"`}},
		{Name: "elsewhere the guarded token is refused", Method: http.MethodGet, URL: "/api/echo", Headers: authHeader(guarded),
			ExpectedStatus: 403, ExpectedContent: []string{"scopes (guarded)"}},
	}
	for _, s := range scenarios {
		s.TestAppFactory = factory
		s.DisableTestAppCleanup = true
		s.Test(t)
	}
}

// A token can only be limited to what its owner holds, and the list for choosing says which those are.
func TestOnlyWhatTheOwnerHolds(t *testing.T) {
	app, tk := newApp(t, Config{Collections: []string{"_superusers", "users"}})
	declare(t, app, scopesv1.Scope{Name: "admin_only", Collections: []string{"_superusers"}, Paths: []string{"/x"}},
		scopesv1.Scope{Name: "clients_only", For: []string{"clients"}, Paths: []string{"/x"}}, scopesv1.Scope{Name: "in_rules"})
	user, err := app.FindAuthRecordByEmail("users", "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	for scope, want := range map[string]string{"admin_only": "can't hold", "clients_only": "doesn't have", "in_rules": "", "deploy": "", "nope": "unknown"} {
		_, _, err := tk.Create(user, CreateOptions{Scopes: []string{scope}})
		if (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("a user's token for %s: %v", scope, err)
		}
	}
	for scope, ok := range map[string]bool{"admin_only": true, "clients_only": true, "in_rules": false} { // rules don't count for superusers
		if _, _, err := tk.Create(superuser(t, app), CreateOptions{Scopes: []string{scope}}); (err == nil) != ok {
			t.Errorf("a superuser's token for %s: %v", scope, err)
		}
	}
	jwt, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	(&tests.ApiScenario{Name: "the list", Method: http.MethodGet, URL: "/api/_c/api-tokens/v1/scopes", Headers: map[string]string{"Authorization": jwt},
		TestAppFactory: func(testing.TB) *tests.TestApp { return app }, DisableTestAppCleanup: true,
		ExpectedStatus: 200, ExpectedContent: []string{`"name":"deploy"`, `"name":"in_rules"`}, NotExpectedContent: []string{"admin_only", "clients_only"}}).Test(t)
}

// An in-process request made with WithScopes is checked like a scoped token's request, whatever credential it carries.
func TestWithScopes(t *testing.T) {
	app, tk := newNotesApp(t)
	user, _ := app.FindAuthRecordByEmail("users", "test@example.com")
	jwt, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	echo, _, _ := tk.Create(user, CreateOptions{Name: "e", Scopes: []string{"echo", "notes:read"}})
	var router *router.Router[*core.RequestEvent]
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		router = se.Router
		// /api/echo/inner?scopes=a,b&method=GET&path=/x replays a request in process, limited to scopes ("-" = none)
		se.Router.Any("/api/echo/inner", func(e *core.RequestEvent) error {
			q := e.Request.URL.Query()
			ctx := e.Request.Context()
			for _, list := range q["scopes"] {
				var scopes []string
				if list != "-" {
					scopes = strings.Split(list, ",")
				}
				ctx = WithScopes(ctx, scopes)
			}
			mux, err := router.BuildMux()
			if err != nil {
				return err
			}
			r := httptest.NewRequestWithContext(ctx, q.Get("method"), q.Get("path"), strings.NewReader(`{"title":"x"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", e.Request.Header.Get("Authorization"))
			r.Header.Set("X-Token-Scope-Notes-Write", "1") // can't widen
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return e.String(http.StatusOK, fmt.Sprintf("%d %s", w.Code, w.Body.String()))
		})
		return se.Next()
	})
	recs := "/api/collections/notes/records"
	inner := func(scopes, method, path string) string {
		return "/api/echo/inner?scopes=" + scopes + "&method=" + method + "&path=" + url.QueryEscape(path)
	}
	jwtH := map[string]string{"Authorization": jwt}
	factory := func(testing.TB) *tests.TestApp { return app }
	for _, s := range []tests.ApiScenario{
		{Name: "no limit: a JWT holds what its account does", Method: http.MethodGet, URL: "/api/echo/inner?method=GET&path=/api/echo", Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`200 `, `"held":"deploy,echo,guarded,notes:path_only,notes:read,notes:write,route"`}},
		{Name: "limited JWT sees only the limit", Method: http.MethodGet, URL: inner("echo", "GET", "/api/echo"), Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`200 `, `"held":"echo"`}},
		{Name: "limited JWT reads notes", Method: http.MethodGet, URL: inner("notes:read", "GET", recs), Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`200 `, `"totalItems":1`}},
		{Name: "read limit can't write", Method: http.MethodGet, URL: inner("notes:read", "POST", recs), Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`403 `, `connection's scopes (notes:read)`}},
		{Name: "a limit off the path is refused", Method: http.MethodGet, URL: inner("notes:read", "GET", "/api/echo"), Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`403 `}},
		{Name: "a nested limit only narrows", Method: http.MethodGet, URL: inner("echo", "GET", "/api/echo") + "&scopes=echo,notes:write", Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`200 `, `"held":"echo"`}},
		{Name: "a nested limit outside the first allows nothing", Method: http.MethodGet, URL: inner("echo", "POST", recs) + "&scopes=notes:write", Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`403 `}},
		{Name: "an empty limit allows nothing", Method: http.MethodGet, URL: inner("-", "GET", "/api/echo"), Headers: jwtH,
			ExpectedStatus: 200, ExpectedContent: []string{`403 `}},
		{Name: "a scoped token under a limit holds the overlap", Method: http.MethodGet, URL: inner("echo,notes:write", "GET", "/api/echo"),
			Headers: authHeader(echo), ExpectedStatus: 200, ExpectedContent: []string{`200 `, `"held":"echo"`}},
	} {
		s.TestAppFactory = factory
		s.DisableTestAppCleanup = true
		s.Test(t)
	}
}

func TestReaches(t *testing.T) {
	_, tk := newNotesApp(t)
	for _, c := range []struct {
		scopes          []string
		method, pattern string
		want            bool
	}{
		{[]string{"notes:read"}, "GET", "/api/collections/notes/records", true},
		{[]string{"notes:read"}, "GET", "/api/collections/notes/records/{id}", true},
		{[]string{"notes:read"}, "GET", "/api/collections/{collection}/records", true},
		{[]string{"notes:read"}, "PATCH", "/api/collections/notes/records/{id}", false},
		{[]string{"notes:read"}, "GET", "/api/collections/other/records", false},
		{[]string{"notes:read"}, "GET", "/api/collections", false},
		{[]string{"notes:read"}, "GET", "/api/health", false},
		{[]string{"notes:write"}, "PATCH", "/api/collections/{collection}/records/{id}", true},
		// Match guards are asked about a stand-in request: no query, so this one never says yes
		{[]string{"guarded"}, "GET", "/api/echo", false},
		{[]string{"guarded"}, "DELETE", "/anything", false},
		{[]string{"route"}, "GET", "/api/route/{id}", true},
		{[]string{"route"}, "POST", "/api/route/{id}", false},
		{[]string{"route"}, "GET", "/api/other", false},
		{nil, "GET", "/api/_c/remote/v1", true},
	} {
		if got := tk.Reaches(c.scopes, c.method, c.pattern); got != c.want {
			t.Errorf("Reaches(%v, %s %s) = %v", c.scopes, c.method, c.pattern, got)
		}
	}
}
