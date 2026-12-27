package vacuum

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The dashboard's part: the sizes and compacting now, for superusers only.
func TestPage(t *testing.T) {
	app := testApp(t)
	bloat(t, app)
	if err := New().Register(app, nil); err != nil {
		t.Fatal(err)
	}
	token := func(collection, email string) string {
		record, err := app.FindAuthRecordByEmail(collection, email)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := record.NewAuthToken()
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	super, user := token(core.CollectionNameSuperusers, "test@example.com"), token("users", "test@example.com")

	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var mux http.Handler
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(se *core.ServeEvent) error {
		mux, err = se.Router.BuildMux()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	do := func(method, path, tok string) (int, string) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", tok)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	if code, body := do(http.MethodGet, "/_/extensions.js", ""); code != http.StatusOK || !strings.Contains(body, "mount:settingsSection:vacuum") {
		t.Errorf("the dashboard: %d, without the part", code)
	}
	for _, c := range [][2]string{{http.MethodGet, "/api/_ext/vacuum"}, {http.MethodPost, "/api/_ext/vacuum/run"}} {
		for _, tok := range []string{"", user} {
			if code, body := do(c[0], c[1], tok); code != http.StatusUnauthorized && code != http.StatusForbidden {
				t.Errorf("%s %s for a non-superuser: %d %s", c[0], c[1], code, body)
			}
		}
	}

	sizes := func() pageState {
		code, body := do(http.MethodGet, "/api/_ext/vacuum", super)
		var out pageState
		if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil {
			t.Fatalf("sizes: %d %s %v", code, body, err)
		}
		if len(out.Databases) != 2 || out.Databases[0].File != "data.db" || out.Databases[1].File != "auxiliary.db" {
			t.Fatalf("databases: %+v", out.Databases)
		}
		return out
	}
	before := sizes()
	if before.Running || before.Databases[0].Size < 4_000_000 || before.Databases[0].Free < 1_000_000 {
		t.Fatalf("before: %+v", before)
	}
	if code, body := do(http.MethodPost, "/api/_ext/vacuum/run", super); code != http.StatusOK || strings.TrimSpace(body) != `{"running":false}` {
		t.Fatalf("run: %d %s", code, body)
	}
	if after := sizes(); after.Running || after.Databases[0].Size >= before.Databases[0].Size || after.Databases[0].Free >= before.Databases[0].Free {
		t.Fatalf("after: %+v", after)
	}
}
