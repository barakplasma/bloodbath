package oauthserver

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// selfRegistered registers a client through the register endpoint's path (dynamic) and returns an authorize query.
func selfRegistered(t *testing.T, e *env, redirect string) url.Values {
	t.Helper()
	c, _, err := e.srv.AddClient("Some app", []string{redirect}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	q := authorizeQuery()
	q.Set("client_id", c.Id)
	q.Set("redirect_uri", redirect)
	return q
}

// stays checks that the last answer is the server's own page naming host, with a link carrying the error.
func stays(t *testing.T, what string, b *browser, res *http.Response, status int, host, link string) {
	t.Helper()
	if loc := res.Header.Get("Location"); res.StatusCode != status || loc != "" {
		t.Fatalf("%s: %d to %q, want the server's own page (%d)", what, res.StatusCode, loc, status)
	}
	if page := html.UnescapeString(b.page); !strings.Contains(page, "Go to "+host) || !strings.Contains(page, `href="`+link) {
		t.Fatalf("%s: the page doesn't name %s and link to %s: %s", what, host, link, b.page)
	}
}

// A client that registered itself chose its own redirect address, so an error never sends the browser there: the
// server shows a page that names the address (RFC 9700 4.11.2).
func TestSelfRegisteredClientErrorsStayHere(t *testing.T) {
	e := newEnv(t, Config{DynamicRegistration: true})
	authorize := e.url + authorizePath + "?"
	bad := []struct{ key, value, code string }{
		{"scope", "nope", "invalid_scope"},
		{"response_type", "token", "unsupported_response_type"},
		{"code_challenge", "", "invalid_request"},
		{"account", "nope", "invalid_request"},
		{"resource", "https://other.example.com/mcp", "invalid_target"},
	}
	for _, r := range []struct{ redirect, host string }{
		{"https://app.example.com/cb", "app.example.com"},
		{"http://127.0.0.1:4321/cb", "an app on this computer"},
		{"someapp://claude.ai/cb", "someapp://claude.ai"},
		{"com.example.app:/cb", "com.example.app:"},
	} {
		for _, tc := range bad {
			q := selfRegistered(t, e, r.redirect)
			q.Set(tc.key, tc.value)
			b := newBrowser(t)
			res := b.get(authorize + q.Encode())
			stays(t, r.redirect+" "+tc.code, b, res, http.StatusBadRequest, r.host, r.redirect+"?error="+tc.code)
		}
	}

	// signed in: the same for a bad request and for Deny
	q := selfRegistered(t, e, "https://app.example.com/cb")
	b := newBrowser(t)
	b.get(authorize + q.Encode())
	b.submit("password", map[string]string{"collection": "_superusers", "email": "test@example.com", "password": "1234567890"})
	if !b.has("wants to access") {
		t.Fatalf("consent: %d %s", b.status, b.page)
	}
	res := b.submit("deny", nil)
	stays(t, "deny", b, res, http.StatusOK, "app.example.com", "https://app.example.com/cb?error=access_denied&state=st")
	q.Set("scope", "nope")
	res = b.get(authorize + q.Encode())
	stays(t, "signed in", b, res, http.StatusBadRequest, "app.example.com", "https://app.example.com/cb?error=invalid_scope")
}

// The way back from an OAuth2 provider checks the request again, before the person is signed in here.
func TestSelfRegisteredClientProviderCallback(t *testing.T) {
	e := newEnv(t, Config{DynamicRegistration: true})
	oidc := fakeOIDC(t, "oidc-1", "oidc@example.com")
	users, _ := e.app.FindCollectionByNameOrId("users")
	users.OAuth2.Providers = []core.OAuth2ProviderConfig{{Name: "oidc", ClientId: "cid", ClientSecret: "secret",
		AuthURL: oidc.URL + "/auth", TokenURL: oidc.URL + "/token", UserInfoURL: oidc.URL + "/userinfo"}}
	if err := e.app.Save(users); err != nil {
		t.Fatal(err)
	}
	q := selfRegistered(t, e, "https://app.example.com/cb")
	q.Set("account", "users")
	b := newBrowser(t)
	b.get(e.url + authorizePath + "?" + q.Encode())
	loc, _ := url.Parse(b.submit("oauth2:oidc", nil).Header.Get("Location"))
	if loc.Query().Get("state") == "" {
		t.Fatalf("to the provider: %s", loc)
	}
	// the account type stops being offered while the person is at the provider
	users.OAuth2.Enabled, users.PasswordAuth.Enabled, users.OTP.Enabled, users.MFA.Enabled = false, false, false, false
	if err := e.app.Save(users); err != nil {
		t.Fatal(err)
	}
	res := b.get(e.url + providerCallbackPath + "?code=good-code&state=" + url.QueryEscape(loc.Query().Get("state")))
	stays(t, "callback", b, res, http.StatusBadRequest, "app.example.com", "https://app.example.com/cb?error=invalid_request")
}

// A client that registered itself still connects: Allow sends the browser back with a code.
func TestSelfRegisteredClientConnects(t *testing.T) {
	e := newEnv(t, Config{DynamicRegistration: true})
	for _, redirect := range []string{"https://claude.ai/api/mcp/auth_callback", "http://127.0.0.1:4321/cb", "someapp://cb"} {
		q := selfRegistered(t, e, redirect)
		b := newBrowser(t)
		b.get(e.url + authorizePath + "?" + q.Encode())
		b.submit("password", map[string]string{"collection": "_superusers", "email": "test@example.com", "password": "1234567890"})
		res := b.submit("allow", nil)
		loc, _ := url.Parse(res.Header.Get("Location"))
		if res.StatusCode != http.StatusFound || !strings.HasPrefix(loc.String(), redirect+"?") || loc.Query().Get("state") != "st" {
			t.Fatalf("%s: %d %s", redirect, res.StatusCode, loc)
		}
		verifier, _ := pkce()
		if st, tok := postToken(t, e.url, url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")},
			"redirect_uri": {redirect}, "client_id": {q.Get("client_id")}, "code_verifier": {verifier}}); st != 200 {
			t.Fatalf("%s: token %d %v", redirect, st, tok)
		}
	}
}

// A client a superuser set up keeps the standard error redirect (RFC 6749 4.1.2.1).
func TestAddedClientErrorRedirect(t *testing.T) {
	e := newEnv(t, Config{})
	c, _, err := e.srv.AddClient("Our app", []string{"https://app.example.com/cb"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	q := authorizeQuery()
	q.Set("client_id", c.Id)
	q.Set("redirect_uri", "https://app.example.com/cb")
	q.Set("scope", "nope")
	res := newBrowser(t).get(e.url + authorizePath + "?" + q.Encode())
	if loc := res.Header.Get("Location"); res.StatusCode != http.StatusFound || !strings.HasPrefix(loc, "https://app.example.com/cb?error=invalid_scope") {
		t.Fatalf("%d %s", res.StatusCode, loc)
	}
}
