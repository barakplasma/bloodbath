package bulkmail

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

// The dashboard loads bulk mail's screens with its other extensions' scripts.
func TestDashboardScript(t *testing.T) {
	app, bm := newApp(t, Config{})
	defer bm.StopSender()
	script, err := os.ReadFile("ui/main.js")
	if err != nil {
		t.Fatal(err)
	}
	sc := tests.ApiScenario{Name: "extensions.js", Method: http.MethodGet, URL: "/_/extensions.js", ExpectedStatus: 200,
		ExpectedContent: []string{strings.TrimSpace(string(script))}, DisableTestAppCleanup: true,
		TestAppFactory: func(testing.TB) *tests.TestApp { return app }}
	sc.Test(t)
}

// What the dashboard says before a campaign starts or is canceled.
func TestReach(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	app, bm := newApp(t, Config{Rate: 1000, Now: func() time.Time { return now }})
	users := verifiedUsers(t, app)
	c := newCampaign(t, app, nil)
	save := func(fields map[string]any) {
		t.Helper()
		var err error
		if c, err = bm.campaign(c.Id); err != nil {
			t.Fatal(err)
		}
		c.Load(fields)
		if err := app.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, want reach) {
		t.Helper()
		got, err := bm.reach(c.Id)
		if err != nil || got.Count != want.Count || got.Suppressed != want.Suppressed || got.Mailed != want.Mailed ||
			!got.At.Equal(want.At) || (got.Problem != "") != (want.Problem != "") {
			t.Fatalf("%s: got %+v %v, want %+v", name, got, err, want)
		}
	}
	all := len(users)
	check("a draft", reach{Count: all})

	if _, err := bm.Suppress(users[0].Email(), ReasonManual, "dashboard", ""); err != nil {
		t.Fatal(err)
	}
	check("one suppressed", reach{Count: all - 1, Suppressed: 1})

	at := now.Add(time.Hour)
	save(map[string]any{"scheduled_at": at})
	check("a time to come", reach{Count: all - 1, Suppressed: 1, At: at})
	save(map[string]any{"scheduled_at": now.Add(-time.Hour)})
	check("a time that passed is now", reach{Count: all - 1, Suppressed: 1})

	save(map[string]any{"subject": ""})
	check("no subject", reach{Count: all - 1, Suppressed: 1, Problem: "why"})
	save(map[string]any{"subject": "Hi", "scheduled_at": ""})

	if _, err := bm.Start(c.Id); err != nil {
		t.Fatal(err)
	}
	drain(t, bm)
	check("sent already: the run has the suppressed address too, as skipped", reach{Mailed: all})

	if _, err := bm.reach("missing"); err == nil {
		t.Fatal("a campaign that isn't there")
	}
}

// The unpublished routes the dashboard's screens call are for superusers.
func TestScreenRoutes(t *testing.T) {
	app, bm := newApp(t, Config{})
	defer bm.StopSender()
	c := newCampaign(t, app, nil)
	tpl := newMailTemplate(t, app, nil)
	if _, err := bm.Send("welcome", SendInput{To: "a@example.test", Hold: time.Hour}); err != nil {
		t.Fatal(err)
	}
	send := templateSends(t, app, tpl.Id)[0]

	const base = "/api/_ext/bulkmail/"
	routes := []tests.ApiScenario{
		{Name: "reach", Method: http.MethodGet, URL: base + "reach?campaign=" + c.Id, ExpectedContent: []string{`"count":`, `"suppressed":0`, `"problem":""`}},
		{Name: "template preview", Method: http.MethodPost, URL: base + "templates/preview",
			ExpectedContent: []string{`"to":"b@example.test"`, `"subject":"Welcome`, `"html":`, `"text":`}},
		{Name: "template test", Method: http.MethodPost, URL: base + "templates/test", ExpectedContent: []string{`"sent":true`}},
		{Name: "cancel a send", Method: http.MethodPost, URL: base + "templates/cancel", ExpectedContent: []string{`"status":"canceled"`}},
	}
	bodies := map[string]string{
		"template preview": `{"template":"welcome","about":"b@example.test"}`,
		"template test":    `{"template":"welcome","to":"me@example.test"}`,
		"cancel a send":    `{"send":"` + send.Id + `"}`,
	}
	run := func(sc tests.ApiScenario) {
		if b := bodies[sc.Name]; b != "" {
			sc.Body = strings.NewReader(b)
		}
		sc.DisableTestAppCleanup = true
		sc.TestAppFactory = func(testing.TB) *tests.TestApp { return app }
		sc.Test(t)
	}
	for _, sc := range routes { // a guest first: nothing is sent or canceled
		sc.ExpectedStatus, sc.ExpectedContent = 401, []string{`"data":{}`}
		run(sc)
	}
	if app.TestMailer.TotalSend() != 0 || templateSends(t, app, tpl.Id)[0].GetString("status") != SendHeld {
		t.Fatal("a guest's call did something")
	}
	for _, sc := range routes {
		sc.Headers = map[string]string{"Authorization": superuserToken}
		sc.ExpectedStatus = 200
		run(sc)
	}
	if row, err := app.FindRecordById(TemplateSendsId, send.Id); err != nil || row.GetString("status") != SendCanceled {
		t.Fatalf("not canceled: %v %v", row, err)
	}
	if m := app.TestMailer.LastMessage(); m.To[0].Address != "me@example.test" {
		t.Fatalf("test sent to %v", m.To)
	}
}
