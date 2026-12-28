package llmsearch

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	searchv1 "pocketone.dev/ext/contracts/llm/search/v1"
	"pocketone.dev/ext/extkit"
)

// The dashboard has the Search pages, and shows a document's text, or its
// start when it's long, to superusers only.
func TestScreens(t *testing.T) {
	factory := func(t testing.TB) *tests.TestApp {
		app, _, s := setup(t.(*testing.T))
		if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "help"}); err != nil {
			t.Fatal(err)
		}
		add(t.(*testing.T), s, "help", "guide.md", guide)
		add(t.(*testing.T), s, "help", "long.txt", strings.Repeat("é", shownText)+" the end")
		return app.(*tests.TestApp)
	}
	token := func(collection, email string) map[string]string {
		app := factory(t)
		r, err := app.FindAuthRecordByEmail(collection, email)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := r.NewAuthToken()
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{"Authorization": tok}
	}
	super := token(core.CollectionNameSuperusers, "test@example.com")
	document := func(bucket, source, name string) string {
		return "/api/_ext/llm-search/document?" + url.Values{"bucket": {bucket}, "source": {source}, "name": {name}}.Encode()
	}
	for _, sc := range []tests.ApiScenario{
		{Name: "script", URL: "/_/extensions.js", ExpectedStatus: 200,
			ExpectedContent: []string{`superuserOnly("#/ai/search/{bucket}"`, `function documentText(`}},
		{Name: "document", URL: document("help", "guide.md", "guide.md"), Headers: super, ExpectedStatus: 200,
			ExpectedContent: []string{`"text":"# Lighthouse`, `"whole":true`, `"file":"/api/files/`}, NotExpectedContent: []string{`"problem"`}},
		{Name: "the start of a long one", URL: document("help", "long.txt", "long.txt"), Headers: super, ExpectedStatus: 200,
			ExpectedContent: []string{`"whole":false`}, NotExpectedContent: []string{"the end"}},
		{Name: "no such document", URL: document("help", "guide.md", "other.md"), Headers: super, ExpectedStatus: 404, ExpectedContent: []string{`"not_found"`}},
		{Name: "no such source", URL: document("help", "other.md", "other.md"), Headers: super, ExpectedStatus: 404, ExpectedContent: []string{`"not_found"`}},
		{Name: "no such bucket", URL: document("other", "guide.md", "guide.md"), Headers: super, ExpectedStatus: 404, ExpectedContent: []string{`"not_found"`}},
		{Name: "a guest", URL: document("help", "guide.md", "guide.md"), ExpectedStatus: 401, ExpectedContent: []string{`"data":{}`}},
		{Name: "a user", URL: document("help", "guide.md", "guide.md"), Headers: token("users", "test@example.com"), ExpectedStatus: 403, ExpectedContent: []string{`"data":{}`}},
	} {
		sc.Method, sc.TestAppFactory, sc.DisableTestAppCleanup = http.MethodGet, factory, true
		sc.Test(t)
	}
}
