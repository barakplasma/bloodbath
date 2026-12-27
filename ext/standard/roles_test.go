package standard_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/standard"
)

// Contract grants give an account that isn't a superuser nothing here: roles/v1 has no operations, settings section or
// MCP tool, and holding every grant opens neither the collections of roles nor an account's field.
func TestEveryGrantGivesNoRoles(t *testing.T) {
	app, h := newApp(t, standard.New(), nil)
	r := rolesv1.Contract.Must(app)
	if err := r.Define(app, rolesv1.Setup{Roles: []rolesv1.Role{{Name: "hush_role", Scopes: []string{"hush_scope"}}}, Collections: []string{"users"}}); err != nil {
		t.Fatal(err)
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.ListRule, users.ViewRule, users.CreateRule, users.UpdateRule = types.Pointer(""), types.Pointer(""), types.Pointer(""), types.Pointer("")
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	account := func(email string) *core.Record {
		u := core.NewRecord(users)
		u.SetEmail(email)
		u.SetPassword("password123")
		if err := app.Save(u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	me, other := account("me@example.com"), account("other@example.com")
	if err := r.Assign(app, other, []string{"hush_role"}); err != nil {
		t.Fatal(err)
	}
	scopesv1.AddDefault(app, "test", scopesv1.Default{Name: "everything", Who: "users", Grant: []string{"*@all"}, Description: "Everything."})
	token, err := me.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}

	// the grants do work
	code, sections := call("GET", "/api/_c/settings/v1", "")
	if code != 200 || !strings.Contains(sections, `"scopes"`) {
		t.Fatalf("settings: %d %s", code, sections)
	}
	if strings.Contains(sections, `"extension":"roles"`) || strings.Contains(sections, "hush_") {
		t.Errorf("settings/v1 leads to roles: %s", sections)
	}
	for _, w := range extkit.Wires() {
		if strings.HasPrefix(string(w.ID), "roles") {
			t.Errorf("%s has operations", w.ID)
		}
	}
	for _, path := range []string{"/api/_c/roles/v1", "/api/_ext/roles", "/api/_ext/roles/"} {
		if code, body := call("GET", path, ""); code != 404 {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	if code, body := call("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); strings.Contains(body, `"name":"roles`) || strings.Contains(body, "hush_") {
		t.Errorf("mcp: %d %s", code, body)
	}

	role, err := app.FindFirstRecordByData("_roles_roles", "name", "hush_role")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"_roles_roles"} {
		base := "/api/collections/" + c + "/records"
		for _, q := range [][3]string{{"GET", base, ""}, {"GET", base + "/" + role.Id, ""}, {"POST", base, `{"name":"mine"}`}, {"PATCH", base + "/" + role.Id, `{"name":"mine"}`}, {"DELETE", base + "/" + role.Id, ""}} {
			if code, body := call(q[0], q[1], q[2]); code < 400 || strings.Contains(body, "hush_") {
				t.Errorf("%s %s: %d %s", q[0], q[1], code, body)
			}
		}
	}
	give, _ := json.Marshal(map[string]any{"roles": []string{role.Id}, "roles+": role.Id})
	call("PATCH", "/api/collections/users/records/"+me.Id, string(give))
	if code, body := call("GET", "/api/collections/users/records?expand=roles", ""); code != http.StatusOK || strings.Contains(body, role.Id) || strings.Contains(body, "hush_") {
		t.Errorf("read: %d %s", code, body)
	}
	fresh, err := app.FindRecordById("users", me.Id)
	if err != nil {
		t.Fatal(err)
	}
	if names, err := r.Names(app, fresh); err != nil || len(names) != 0 {
		t.Errorf("the account has roles %q %v", names, err)
	}
}
