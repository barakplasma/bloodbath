package roles_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/superdash/superdashtest"
)

// PocketBase's dashboard has the Roles screen, and only a superuser can turn roles on for a collection with it.
func TestScreenInPocketBasesDashboard(t *testing.T) {
	s := superdashtest.New(t, nil, kv.New(), scopes.New(), roles.New())
	if js := s.Body(s.Do("GET", "/_/extensions.js", nil, nil)); !strings.Contains(js, `settingsPages ||= {}).roles`) {
		t.Fatal("PocketBase's dashboard has no Roles screen")
	}
	as := func(collection, email string) func(*http.Request) {
		rec, err := s.App.FindAuthRecordByEmail(collection, email)
		if err != nil {
			t.Fatal(err)
		}
		token, err := rec.NewAuthToken()
		if err != nil {
			t.Fatal(err)
		}
		return func(r *http.Request) { r.Header.Set("Authorization", token) }
	}
	turnOn := func(collection string, who func(*http.Request)) int {
		return s.Do("POST", "/api/_ext/roles/collections", url.Values{"collection": {collection}}, who).StatusCode
	}
	hasField := func(c string) bool { return s.Collection(c).Fields.GetByName("roles") != nil }

	if got := turnOn("users", as("users", devusers.UserEmail)); got != http.StatusForbidden || hasField("users") {
		t.Errorf("a user turns roles on: %d", got)
	}
	super := as(core.CollectionNameSuperusers, devusers.SuperuserEmail)
	if got := turnOn(core.CollectionNameSuperusers, super); got != http.StatusBadRequest {
		t.Errorf("roles for superusers: %d", got)
	}
	if got := turnOn("users", super); got != http.StatusNoContent || !hasField("users") {
		t.Errorf("roles for users: %d", got)
	}
	s.App.Settings().Meta.HideControls = true
	if got := turnOn("users", super); got != http.StatusForbidden {
		t.Errorf("while collections can't be changed: %d", got)
	}
}
