package fleetmap_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	fleetmap "pocketone.dev/ext/fleet-map"
)

// The dashboard loads the map, and its styles.
func TestScreenIsInTheDashboard(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	if err := fleetmap.New().Register(app, nil); err != nil {
		t.Fatal(err)
	}
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(se *core.ServeEvent) error {
		mux, err := se.Router.BuildMux()
		if err != nil {
			return err
		}
		for path, has := range map[string]string{"/_/extensions.js": `"#/fleet-map"`, "/_/extensions/fleet-map/map.css": ".fleet-map"} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), has) {
				t.Errorf("%s: %d, without %s", path, rec.Code, has)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
