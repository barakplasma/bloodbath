package paddle_test

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"pocketone.dev/ext/billing"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/paddle"
	"pocketone.dev/ext/settings"
)

// The steps on the settings page: their script is in the dashboard's, and they get the webhook's events from the section.
func TestSetupSteps(t *testing.T) {
	factory := func(t testing.TB) *tests.TestApp {
		app, err := tests.NewTestApp()
		if err != nil {
			t.Fatal(err)
		}
		exts := []extkit.Extension{kv.New(), settings.New(), billing.New(billing.Config{}), paddle.New(paddle.Config{})}
		if _, err := extkit.Setup(app, exts, nil, nil); err != nil {
			t.Fatal(err)
		}
		return app
	}
	app := factory(t)
	defer app.Cleanup()
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	token, err := su.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range []tests.ApiScenario{
		{Name: "script", Method: http.MethodGet, URL: "/_/extensions.js", ExpectedStatus: 200,
			ExpectedContent: []string{"mount:settingsSection:paddle", "processorSteps(el"}, TestAppFactory: factory},
		{Name: "events", Method: http.MethodGet, URL: "/api/_c/settings/v1/get?extension=paddle", ExpectedStatus: 200,
			Headers: map[string]string{"Authorization": token}, ExpectedContent: []string{`"events":["` + paddle.Events[0]}, TestAppFactory: factory},
	} {
		sc.Test(t)
	}
}
