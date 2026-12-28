package apitokens

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The dashboard loads the tokens page.
func TestScreenIsInTheDashboard(t *testing.T) {
	app, _ := newApp(t, Config{})
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(se *core.ServeEvent) error {
		mux, err := se.Router.BuildMux()
		if err != nil {
			return err
		}
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_/extensions.js", nil))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `settingsPages ||= {})["api-tokens"]`) {
		t.Fatalf("%d, without the page", rec.Code)
	}
}
