package llm_test

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

// The dashboard's script has the AI pages.
func TestUI(t *testing.T) {
	(&tests.ApiScenario{
		Name: "script", Method: http.MethodGet, URL: "/_/extensions.js", ExpectedStatus: 200,
		ExpectedContent:       []string{`"#/ai/usage"`, `"#/ai/providers"`, `"#/ai/models"`, `"#/ai/limits"`},
		DisableTestAppCleanup: true,
		TestAppFactory: func(tb testing.TB) *tests.TestApp {
			app, _ := setup(tb.(*testing.T))
			return app.(*tests.TestApp)
		},
	}).Test(t)
}
