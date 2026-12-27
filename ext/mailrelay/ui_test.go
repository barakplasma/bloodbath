package mailrelay_test

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/mailrelay"
)

// The Mail Relay page's script is in the dashboard's.
func TestPage(t *testing.T) {
	(&tests.ApiScenario{Method: http.MethodGet, URL: "/_/extensions.js", ExpectedStatus: 200,
		ExpectedContent: []string{"settingsPages ||= {}).mailrelay"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			app, err := tests.NewTestApp()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := extkit.Setup(app, []extkit.Extension{
				mailrelay.New(mailrelay.Config{Domain: "mail.test", Upstream: nopUpstream{}})}, nil, nil); err != nil {
				t.Fatal(err)
			}
			return app
		}}).Test(t)
}
