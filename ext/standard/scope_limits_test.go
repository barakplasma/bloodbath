package standard_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	apitokens "pocketone.dev/ext/api-tokens"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/mcp"
	"pocketone.dev/ext/pages"
	"pocketone.dev/ext/standard"
)

// What a limited token, or an app someone connected, must not get around: every way to a record, a file or a new token
// counts only the scopes it's limited to.

type limits struct {
	t      *testing.T
	app    *pocketbase.PocketBase
	h      http.Handler
	users  *core.Collection
	posts  *core.Collection
	tokens *apitokens.Tokens
}

func has(n string) string { return `@request.auth.scopes ?= "` + n + `"` }

var limitsSet = standard.New

const limitsHooks = `
	$scopes.declare({
		media: { label: 'x', for: ['*'], paths: ['/api/files/'] },
		bulk: { label: 'x', for: ['*'], paths: ['/api/batch'] },
		live: { label: 'x', for: ['*'], paths: ['/api/realtime'] },
		content: { label: 'x', for: ['*'], paths: ['/api/collections/posts', '/api/collections/odd', '/api/collections/legacy', '/api/collections/viausers', '/api/collections/viaback', '/api/collections/viaowner', '/api/collections/users'] },
		vals: { label: 'Label of vals', values: 'v' },
		report: { label: 'x', for: ['*'], paths: ['/report'] },
	})
	$scopes.declare({ 'posts:own': 'Label of posts:own', 'posts:all': 'Label of posts:all', 'users:edit': 'Label of users:edit' }, { group: 'Blog' })
	routerAdd('GET', '/{slug}', (e) => e.json(200, { who: e.auth ? e.auth.id : '' }))
`

func newLimits(t *testing.T, hooks string) *limits {
	t.Helper()
	app, h := newApp(t, limitsSet(), map[string]string{"main.pb.js": hooks})
	p := &limits{t: t, app: app, h: h, tokens: apitokens.For(app)}
	names := []string{"posts:own", "posts:all", "users:edit", "vals"}
	setup := rolesv1.Setup{Collections: []string{"users"},
		Roles: []rolesv1.Role{{Name: "author", Scopes: []string{"posts:own"}}, {Name: "editor", Scopes: names}}}
	if err := rolesv1.Contract.Must(app).Define(app, setup); err != nil {
		t.Fatal(err)
	}
	p.users, _ = app.FindCollectionByNameOrId("users")
	odd := core.NewBaseCollection("odd")
	odd.Fields.Add(&core.TextField{Name: "title"})
	eq := `@request.auth.scopes = "posts:own"` // "=" where "?=" was meant: every scope must be it
	odd.ListRule, odd.ViewRule, odd.CreateRule = types.Pointer(eq), types.Pointer(eq), types.Pointer(eq)
	p.save(odd)
	posts := core.NewBaseCollection("posts")
	posts.Fields.Add(&core.TextField{Name: "title"}, &core.RelationField{Name: "owner", CollectionId: p.users.Id, MaxSelect: 1},
		&core.RelationField{Name: "odd", CollectionId: odd.Id, MaxSelect: 1}, &core.FileField{Name: "doc", Protected: true, MaxSelect: 1})
	posts.ListRule = types.Pointer(has("posts:own") + " || " + has("posts:all"))
	posts.ViewRule = types.Pointer(has("posts:all"))
	posts.UpdateRule = types.Pointer("(" + has("posts:own") + " && owner = @request.auth.id) || " + has("posts:all"))
	p.save(posts)
	p.posts = posts
	return p
}

func (p *limits) save(m core.Model) {
	p.t.Helper()
	if err := p.app.Save(m); err != nil {
		p.t.Fatal(err)
	}
}

func (p *limits) account(c, email string, rs ...string) *core.Record {
	p.t.Helper()
	col, _ := p.app.FindCollectionByNameOrId(c)
	u := core.NewRecord(col)
	u.SetEmail(email)
	u.SetPassword("password123")
	p.save(u)
	if len(rs) > 0 {
		if err := rolesv1.Contract.Must(p.app).Assign(p.app, u, rs); err != nil {
			p.t.Fatal(err)
		}
	}
	return u
}

func (p *limits) new(c string, data map[string]any) *core.Record {
	p.t.Helper()
	col, err := p.app.FindCollectionByNameOrId(c)
	if err != nil {
		p.t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.Load(data)
	return r
}

func (p *limits) rec(c string, data map[string]any) *core.Record {
	p.t.Helper()
	r := p.new(c, data)
	p.save(r)
	return r
}

func (p *limits) token(owner *core.Record, scopes ...string) string {
	p.t.Helper()
	s, _, err := p.tokens.Create(owner, apitokens.CreateOptions{Name: "t", Scopes: scopes})
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p *limits) session(u *core.Record) string { s, _ := u.NewAuthToken(); return s }

func (p *limits) call(bearer, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func cut(s string) string {
	if len(s) > 400 {
		return s[:400]
	}
	return s
}

// a token limited to one scope sees, through expand, what its owner may not see.
func TestLimitExpandNoToYes(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	o := p.rec("odd", map[string]any{"title": "SECRET"})
	p.rec("posts", map[string]any{"title": "a", "odd": o.Id, "owner": ed.Id})
	path := "/api/collections/posts/records?expand=odd"
	_, whole := p.call(p.session(ed), "GET", path, "")
	_, limited := p.call(p.token(ed, "posts:own"), "GET", path, "")
	if strings.Contains(whole, "SECRET") {
		t.Fatal("setup: the owner sees it")
	}
	if strings.Contains(limited, "SECRET") {
		t.Errorf("limited token reads what its owner can't: %s", cut(limited))
	}
	// a client filter goes through the other collection's list rule
	path = "/api/collections/posts/records?filter=" + url.QueryEscape(`odd.title ~ "SECRET"`)
	_, whole = p.call(p.session(ed), "GET", path, "")
	_, limited = p.call(p.token(ed, "posts:own"), "GET", path, "")
	if !strings.Contains(whole, `"totalItems":1`) && strings.Contains(limited, `"totalItems":1`) {
		t.Errorf("filter on a relation: limited token finds what its owner can't")
	}
}

func TestLimitBatchNoToYes(t *testing.T) {
	p := newLimits(t, limitsHooks)
	p.app.Settings().Batch.Enabled = true
	p.save(p.app.Settings())
	ed := p.account("users", "e@example.com", "editor")
	body := `{"requests":[{"method":"POST","url":"/api/collections/odd/records","body":{"title":"x"}}]}`
	c0, _ := p.call(p.session(ed), "POST", "/api/batch", body)
	c1, _ := p.call(p.token(ed, "bulk", "posts:own"), "POST", "/api/batch", body)
	if c0 != 200 && c1 == 200 {
		t.Error("a limited token creates in a batch what its owner can't")
	}
}

func TestLimitRealtime(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	sub := func(bearer, to string) subscriptions.Client {
		c := subscriptions.NewDefaultClient()
		p.app.SubscriptionsBroker().Register(c)
		if code, b := p.call(bearer, "POST", "/api/realtime", `{"clientId":"`+c.Id()+`","subscriptions":["`+to+`/*"]}`); code != 204 {
			t.Fatalf("%d %s", code, b)
		}
		return c
	}
	got := func(c subscriptions.Client) bool {
		select {
		case _, open := <-c.Channel():
			return open
		case <-time.After(400 * time.Millisecond):
			return false
		}
	}
	there := func(c subscriptions.Client) bool {
		_, err := p.app.SubscriptionsBroker().ClientById(c.Id())
		return err == nil
	}
	secret, record, err := p.tokens.Create(ed, apitokens.CreateOptions{Name: "t", Scopes: []string{"live", "posts:own"}})
	if err != nil {
		t.Fatal(err)
	}
	posts, odd, without := sub(secret, "posts"), sub(secret, "odd"), sub(p.token(ed, "live"), "posts")
	whole, _, err := p.tokens.Create(ed, apitokens.CreateOptions{Name: "whole"})
	if err != nil {
		t.Fatal(err)
	}
	wholes, session := sub(whole, "users"), sub(p.session(ed), "users")

	go p.app.Save(p.new("posts", map[string]any{"title": "a"}))
	if got(without) {
		t.Error("a token without the scope gets the record")
	}
	go p.app.Save(p.new("odd", map[string]any{"title": "a"}))
	if got(odd) {
		t.Error("a limited token gets what its owner doesn't")
	}
	if err := p.app.Delete(record); err != nil {
		t.Fatal(err)
	}
	if there(posts) || there(odd) || !there(without) {
		t.Error("the connections of a deleted token, and only those, end")
	}

	limitOf := func(c subscriptions.Client) ([]string, bool) {
		c, err := p.app.SubscriptionsBroker().ClientById(c.Id())
		if err != nil {
			t.Fatal(err)
		}
		auth, _ := c.Get("auth").(*core.Record)
		if auth == nil || auth.GetString("name") != ed.GetString("name") {
			t.Fatalf("the client has %v", auth)
		}
		return extkit.AuthLimit(auth)
	}
	// the account is saved: every connection has the new record, limited as before
	check := func(how string) {
		t.Helper()
		if scopes, limited := limitOf(without); !limited || !slices.Equal(scopes, []string{"live"}) {
			t.Errorf("%s: a limited connection has %v %v", how, scopes, limited)
		}
		for _, c := range []subscriptions.Client{wholes, session} {
			if scopes, limited := limitOf(c); limited {
				t.Errorf("%s: a connection without a limit has %v", how, scopes)
			}
		}
	}
	reload := func(name string) *core.Record {
		u, err := p.app.FindRecordById("users", ed.Id)
		if err != nil {
			t.Fatal(err)
		}
		u.Set("name", name)
		ed.Set("name", name)
		return u
	}
	check("before")
	go p.app.Save(reload("one")) // the owner's own update reaches connections made with a token too
	if !got(wholes) || !got(session) {
		t.Error("a connection to the account's own record didn't get its update")
	}
	check("saved")
	proxy := &userProxy{}
	proxy.SetProxyRecord(reload("two"))
	saved := make(chan error, 1)
	go func() { saved <- p.app.Save(proxy) }()
	got(wholes)
	got(session)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	check("saved through a type of its own")
	u := reload("three")
	extkit.LimitAuth(u, []string{"content"}) // by a limited request, as "last seen" is
	go func() { saved <- p.app.Save(u) }()
	got(wholes)
	got(session)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	check("saved by a limited request")

	// a token that's changed or expired
	secret, record, err = p.tokens.Create(ed, apitokens.CreateOptions{Name: "t", Scopes: []string{"live"}, Expires: time.Now().Add(1500 * time.Millisecond)})
	if err != nil {
		t.Fatal(err)
	}
	c := sub(secret, "posts")
	record.Set("name", "renamed")
	p.save(record)
	if !there(c) {
		t.Error("renaming a token ended its connection")
	}
	limitOf(c)
	time.Sleep(1600 * time.Millisecond)
	if c, _ := p.app.SubscriptionsBroker().ClientById(c.Id()); c == nil || c.Get("auth") != nil {
		t.Error("the connection of an expired token still has its account")
	}
	secret, record, err = p.tokens.Create(ed, apitokens.CreateOptions{Name: "t", Scopes: []string{"live", "posts:all"}})
	if err != nil {
		t.Fatal(err)
	}
	c = sub(secret, "posts")
	record.Set("scopes", []string{"live"})
	p.save(record)
	if there(c) {
		t.Error("a token's connection outlives a change of its scopes")
	}
}

// Saving the account while limited connections are made leaves none without its limit.
func TestLimitRealtimeRace(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	k := p.token(ed, "live")
	stop, saves := make(chan struct{}), sync.WaitGroup{}
	saves.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			u, _ := p.app.FindRecordById("users", ed.Id)
			u.Set("name", strings.Repeat("n", 1+i%9))
			_ = p.app.Save(u)
		}
	})
	var subs sync.WaitGroup
	for range 6 {
		subs.Go(func() {
			for range 60 {
				c := subscriptions.NewDefaultClient()
				p.app.SubscriptionsBroker().Register(c)
				if code, b := p.call(k, "POST", "/api/realtime", `{"clientId":"`+c.Id()+`","subscriptions":["posts/*"]}`); code != 204 {
					t.Errorf("%d %s", code, b)
				}
			}
		})
	}
	subs.Wait()
	close(stop)
	saves.Wait()
	for _, c := range p.app.SubscriptionsBroker().Clients() {
		auth, _ := c.Get("auth").(*core.Record)
		if _, limited := extkit.AuthLimit(auth); auth == nil || !limited {
			t.Fatal("a connection lost its limit")
		}
	}
}

// A file token also opens backups, for superusers.
func TestLimitBackups(t *testing.T) {
	p := newLimits(t, limitsHooks+`$scopes.declare({ backups: { label: 'x', paths: ['/api/files/', '/api/backups'] } })`)
	su := p.account("_superusers", "s@example.com")
	if err := p.app.CreateBackup("b.zip"); err != nil {
		t.Fatal(err)
	}
	for bearer, want := range map[string]int{p.session(su): 200, p.token(su): 200, p.token(su, "backups"): 200, p.token(su, "media"): 403} {
		_, b := p.call(bearer, "POST", "/api/files/token", "")
		var out struct{ Token string }
		_ = json.Unmarshal([]byte(b), &out)
		if got, _ := p.call("", "GET", "/api/backups/b.zip?token="+out.Token, ""); got != want {
			t.Errorf("downloads a backup: %d, want %d", got, want)
		}
	}
}

func TestLimitFileToken(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	f, _ := filesystem.NewFileFromBytes([]byte("PRIVATE"), "a.txt")
	r := p.rec("posts", map[string]any{"title": "a", "doc": f})
	for bearer, want := range map[string]bool{p.session(ed): true, p.token(ed, "media"): false, p.token(ed, "media", "posts:own"): false, p.token(ed, "media", "posts:all"): true} {
		_, b := p.call(bearer, "POST", "/api/files/token", "")
		var out struct{ Token string }
		if err := json.Unmarshal([]byte(b), &out); err != nil || out.Token == "" {
			t.Fatal(b)
		}
		if _, b := p.call("", "GET", "/api/files/posts/"+r.Id+"/"+r.GetString("doc")+"?token="+out.Token, ""); (b == "PRIVATE") != want {
			t.Errorf("reads the file: want %v: %s", want, b)
		}
	}
}

// API rules don't count for a superuser, so one that only rules check can't limit a superuser's token.
func TestLimitSuperuserToken(t *testing.T) {
	p := newLimits(t, limitsHooks)
	su := p.account("_superusers", "s@example.com")
	if _, _, err := p.tokens.Create(su, apitokens.CreateOptions{Name: "t", Scopes: []string{"posts:own"}}); err == nil {
		t.Error("a superuser's token is limited to posts:own, which would do everything on posts")
	}
	if page, _ := p.consent(su, "posts:own", "", nil); strings.Contains(page, "Label of") {
		t.Error("the consent page offers a superuser scopes that only rules check")
	}
}

// an app with roles of its own, made before ext/roles
func TestLimitAppsOwnRoles(t *testing.T) {
	p := newLimits(t, limitsHooks)
	perms := core.NewBaseCollection("permissions")
	perms.Fields.Add(&core.TextField{Name: "name"})
	p.save(perms)
	roles := core.NewBaseCollection("roles")
	roles.Fields.Add(&core.TextField{Name: "name"}, &core.RelationField{Name: "permissions", CollectionId: perms.Id, MaxSelect: 9})
	p.save(roles)
	staff := core.NewAuthCollection("staff")
	staff.Fields.Add(&core.RelationField{Name: "roles", CollectionId: roles.Id, MaxSelect: 9})
	p.save(staff)
	legacy := core.NewBaseCollection("legacy")
	legacy.ListRule = types.Pointer(`@request.auth.roles.permissions.name ?= "read_legacy"`)
	p.save(legacy)
	p.rec("legacy", nil)
	pr := p.rec("permissions", map[string]any{"name": "read_legacy"})
	ro := p.rec("roles", map[string]any{"name": "r", "permissions": []string{pr.Id}})
	u := p.account("staff", "st@example.com")
	u.Set("roles", []string{ro.Id})
	p.save(u)
	_, whole := p.call(p.session(u), "GET", "/api/collections/legacy/records", "")
	c, limited := p.call(p.token(u, "content"), "GET", "/api/collections/legacy/records", "")
	if !strings.Contains(whole, `"totalItems":1`) {
		t.Fatal(whole)
	}
	if !strings.Contains(limited, `"totalItems":1`) {
		t.Errorf("a path-registered token of an app with its own roles got nothing: %d %s", c, limited)
	}
}

// The other fields that lead to the scopes of the signed-in account.
func TestLimitOtherFields(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	c := core.NewBaseCollection("legacy")
	p.save(c)
	p.rec("legacy", nil)
	for _, rule := range []string{
		`@request.auth.roles.users_via_roles.roles.scopes ~ "posts:all"`,
		`@request.auth.roles.scopes ~ "posts:all"`,
		`@request.auth.roles.scopes:lower ~ "posts:all"`,
		`@request.auth.roles.scopes:length > 0`,
		`@request.auth.scopes:lower ?= "posts:all"`,
		`@request.auth.scopes:length > 2`,
	} {
		c.ListRule = types.Pointer(rule)
		p.save(c)
		if _, b := p.call(p.token(ed, "content"), "GET", "/api/collections/legacy/records", ""); strings.Contains(b, `"totalItems":1`) {
			t.Errorf("%s: a token without the scope passes", rule)
		}
	}
	// two of them in one rule
	c.ListRule = types.Pointer(has("posts:own") + " && " + has("posts:all"))
	p.save(c)
	for bearer, want := range map[string]string{
		p.session(ed): `"totalItems":1`, p.token(ed, "posts:own", "posts:all"): `"totalItems":1`, p.token(ed, "posts:own"): `"totalItems":0`,
	} {
		if _, b := p.call(bearer, "GET", "/api/collections/legacy/records", ""); !strings.Contains(b, want) {
			t.Errorf("want %s: %s", want, b)
		}
	}
}

func TestLimitPaths(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	p.rec("odd", map[string]any{"title": "SECRET"})
	k := p.token(ed, "content")
	for _, path := range []string{"/api/collections/odd/records/", "/api/collections/ODD/records", "/api/collections/odd/%72ecords", "//api/collections/odd/records", "/api/collections/odd%2Frecords"} {
		if _, b := p.call(k, "GET", path, ""); strings.Contains(b, "SECRET") {
			t.Errorf("%s: %s", path, b)
		}
	}
	k = p.token(ed, "posts:own")
	c, b := p.call(k, "GET", "/api%2Fcollections%2Fposts%2Frecords", "")
	if c == 200 && strings.Contains(b, ed.Id) {
		t.Errorf("an encoded path signs the token in on another route: %s", b)
	}
	for _, path := range []string{"/api/collections/users/auth-refresh", "/api/collections/users/auth-refresh/", "/api/collections/users/auth%2Drefresh"} {
		c, b := p.call(p.token(ed, "content"), "POST", path, "")
		if c == 200 {
			t.Errorf("%s: %s", path, cut(b))
		}
	}
	// no row twice
	p.rec("posts", map[string]any{"title": "a", "owner": ed.Id})
	_, b = p.call(p.token(ed, "posts:own", "posts:all"), "GET", "/api/collections/posts/records", "")
	if !strings.Contains(b, `"totalItems":1`) || strings.Count(b, `"title"`) != 1 {
		t.Errorf("count: %s", b)
	}
}

func (p *limits) scopedCtx(u *core.Record, scopes []string, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(apitokens.WithScopes(req.Context(), scopes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.session(u))
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestLimitScopedConnection(t *testing.T) {
	p := newLimits(t, limitsHooks+`
	$scopes.declare({ manage: { label: 'x', for: ['*'], paths: ['/api/_c/api-tokens/v1'] } })`)
	ed := p.account("users", "e@example.com", "editor")
	c, b := p.scopedCtx(ed, []string{"content"}, "POST", "/api/collections/users/auth-refresh", "")
	if c == 200 && strings.Contains(b, `"token"`) {
		t.Error("REFRESH: a scoped connection gets a session token without limits")
	}
	for _, limit := range [][]string{{"report"}, {"manage2"}} { // nothing in common with the token's
		req := httptest.NewRequest("POST", "/api/_c/api-tokens/v1", strings.NewReader(`{"name":"x","scopes":["posts:all"]}`))
		mark, _ := p.app.FindRecordById("users", ed.Id)
		extkit.LimitAuth(mark, limit)
		req = req.WithContext(extkit.WithAuthLimit(req.Context(), mark))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+p.token(ed, "manage"))
		w := httptest.NewRecorder()
		if p.h.ServeHTTP(w, req); w.Code != 403 {
			t.Errorf("two limits with nothing in common make a token: %d %s", w.Code, w.Body)
		}
	}
	c, b = p.scopedCtx(ed, []string{"manage"}, "POST", "/api/_c/api-tokens/v1", `{"name":"x"}`)
	if c == 200 && strings.Contains(b, `"scopes":[]`) {
		t.Errorf("MINT: a scoped connection makes a token with full rights: %s", cut(b))
	}
}

// consent runs the OAuth flow; it returns the consent page and the token answer.
func (p *limits) consent(u *core.Record, scope, resource string, form url.Values) (page string, token map[string]any) {
	p.t.Helper()
	const cb = "http://127.0.0.1:9999/cb"
	_, b := p.call("", "POST", "/api/_c/oauth/v1/register", `{"client_name":"c","redirect_uris":["`+cb+`"]}`)
	var cl struct {
		ID string `json:"client_id"`
	}
	_ = json.Unmarshal([]byte(b), &cl)
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {cl.ID}, "redirect_uri": {cb}, "response_type": {"code"}, "scope": {scope}, "resource": {resource},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}
	send := func(method, target string, f url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(f.Encode()))
		if method == "POST" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.AddCookie(&http.Cookie{Name: "pb_oauth", Value: p.session(u)})
		req.AddCookie(&http.Cookie{Name: "pb_oauth_csrf", Value: strings.Repeat("c", 32)})
		w := httptest.NewRecorder()
		p.h.ServeHTTP(w, req)
		return w
	}
	w := send("GET", "/api/_c/oauth/v1/authorize?"+q.Encode(), nil)
	page = w.Body.String()
	for k, v := range form {
		q[k] = v
	}
	q.Set("csrf", strings.Repeat("c", 32))
	q.Set("step", "allow")
	w = send("POST", "/api/_c/oauth/v1/authorize", q)
	loc, _ := url.Parse(w.Header().Get("Location"))
	if loc == nil || loc.Query().Get("code") == "" {
		p.t.Logf("no code: %d %s", w.Code, w.Header().Get("Location"))
		return page, nil
	}
	w = send("POST", "/api/_c/oauth/v1/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {cl.ID}, "redirect_uri": {cb},
		"code": {loc.Query().Get("code")}, "code_verifier": {verifier}})
	_ = json.Unmarshal(w.Body.Bytes(), &token)
	return page, token
}

func TestLimitOAuthLackedBecomesFull(t *testing.T) {
	p := newLimits(t, `$scopes.declare({ 'posts:own': 'x', 'posts:all': 'x' })`)
	plain := p.account("users", "p@example.com")
	_, tok := p.consent(plain, "posts:all", "http://example.com/mcp", nil)
	if tok != nil && tok["access_token"] != nil && tok["scope"] == "" {
		t.Errorf("asked for posts:all, which the person lacks; the client got full access: %v", tok["scope"])
	}
}

func TestLimitOAuthValueLacked(t *testing.T) {
	p := newLimits(t, limitsHooks)
	plain := p.account("users", "p@example.com")
	_, tok := p.consent(plain, "vals=abc", "", nil)
	if tok != nil && tok["access_token"] != nil && tok["scope"] == "" {
		t.Errorf("asked for vals=abc, which the person lacks; got full access")
	}
	_, tok = p.consent(plain, "vals", "", nil)
	if tok != nil && tok["access_token"] != nil {
		t.Errorf("bare: %v", tok["scope"])
	}
}

func TestLimitOAuthFullNoChoices(t *testing.T) {
	extkit.SetSectionSource(yamlSource{"llm": "enabled: false"})
	defer extkit.SetSectionSource(nil)
	p := newLimits(t, `$scopes.declare({ 'posts:own': 'x', 'posts:all': 'x' })`)
	plain := p.account("users", "p@example.com")
	_, tok := p.consent(plain, "posts:all", "http://example.com/mcp", nil)
	if tok["access_token"] != nil && tok["scope"] == "" {
		t.Errorf("asked for posts:all, which the person lacks; the client got full access")
	}
}

func TestLimitOfflineAccess(t *testing.T) {
	p := newLimits(t, limitsHooks)
	if err := rolesv1.Contract.Must(p.app).Define(p.app, rolesv1.Setup{Roles: []rolesv1.Role{{Name: "x", Scopes: []string{"offline_access"}}}}); err == nil {
		t.Error("a role has a scope named offline_access, which limits nothing")
	}
}

// a scoped MCP connection, end to end
func TestLimitMCP(t *testing.T) {
	p := newLimits(t, limitsHooks)
	p.app.Settings().Batch.Enabled = true
	p.save(p.app.Settings())
	ed := p.account("users", "e@example.com", "editor")
	f, _ := filesystem.NewFileFromBytes([]byte("PRIVATE"), "a.txt")
	r := p.rec("posts", map[string]any{"title": "a", "doc": f})
	tool := func(scopes []string, name string, args map[string]any) string {
		s, _, err := p.tokens.Create(ed, apitokens.CreateOptions{Name: "t", Scopes: scopes, Audience: "http://example.com/mcp"})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		_, b := p.call(s, "POST", "/mcp", string(raw))
		return b
	}
	file := map[string]any{"collection": "posts", "recordId": r.Id, "filename": r.GetString("doc")}
	private := func(b string) bool { return strings.Contains(b, "PRIVATE") || strings.Contains(b, "UFJJVkFURQ") }
	if b := tool([]string{"media"}, "pb_download_file", file); private(b) {
		t.Errorf("a connection limited to media downloads one that takes posts:all: %s", cut(b))
	}
	if b := tool([]string{"media", "posts:all"}, "pb_download_file", file); !private(b) {
		t.Errorf("a connection with posts:all can't download the file: %s", cut(b))
	}
	args := map[string]any{"collection": "posts", "id": r.Id, "data": map[string]any{"title": "x"}}
	for scope, want := range map[string]string{"posts:own": "a", "posts:all": "x"} {
		b := tool([]string{scope}, "pb_update_record", args)
		if got, _ := p.app.FindRecordById("posts", r.Id); got.GetString("title") != want {
			t.Errorf("%s: the title is %q, want %q: %s", scope, got.GetString("title"), want, cut(b))
		}
		r.Set("title", "a")
		p.save(r)
	}
}

func TestLimitPagesPb(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.ts"), []byte(`export function get(ctx: any) {
		let refreshed = ''
		try { refreshed = ctx.pb().collection('users').authRefresh().token } catch (e) {}
		return ctx.res.json({ can: $scopes.can(ctx.auth, 'posts:all'), list: ctx.pb().collection('posts').getList(1, 5).totalItems,
			valid: ctx.pb().authStore.isValid, token: ctx.pb().authStore.token, refreshed })
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	limitsSet = func() *standard.Set { s := standard.New(); s.Pages = pages.New(pages.Config{Dir: dir}); return s }
	defer func() { limitsSet = standard.New }()
	p := newLimits(t, strings.Replace(limitsHooks, "routerAdd('GET', '/{slug}'", "routerAdd('GET', '/zz/{slug}'", 1))
	ed := p.account("users", "e@example.com", "editor")
	p.rec("posts", map[string]any{"title": "a"})
	for bearer, want := range map[string]string{
		p.session(ed): `"list":1`, p.token(ed, "report"): `"list":0`, p.token(ed, "report", "posts:all"): `"list":1`,
	} {
		_, b := p.call(bearer, "GET", "/report", "")
		if !strings.Contains(b, want) || !strings.Contains(b, `"valid":true`) {
			t.Errorf("ctx.pb(): want %s: %s", want, b)
		}
		if strings.HasPrefix(bearer, "pbt_") {
			var out struct{ Token, Refreshed string }
			_ = json.Unmarshal([]byte(b), &out)
			for _, session := range []string{out.Token, out.Refreshed} {
				if _, b := p.call(session, "GET", "/api/collections/posts/records", ""); strings.Contains(b, `"totalItems":1`) {
					t.Error("ctx.pb() gives a limited request's page a session without the limit")
				}
			}
		}
	}
}

func TestLimitRolesOff(t *testing.T) {
	// `roles: {enabled: false}` in pocketone.yaml, on an app that used roles: its collections and the rules stay
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	p.rec("posts", map[string]any{"title": "a"})
	k := p.token(ed, "content")
	_, before := p.call(k, "GET", "/api/collections/posts/records", "")
	dir := p.app.DataDir()
	if err := p.app.ResetBootstrapState(); err != nil {
		t.Fatal(err)
	}
	extkit.SetSectionSource(yamlSource{"roles": "enabled: false"})
	defer extkit.SetSectionSource(nil)
	hooks := filepath.Join(filepath.Dir(dir), "pb_hooks")
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dir, HideStartBanner: true})
	if err := standard.New().Register(app, jsvm.Config{HooksDir: hooks, HooksPoolSize: 1}); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ResetBootstrapState()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, on := rolesv1.Contract.Of(app); on {
		t.Fatal("setup: roles is on")
	}
	p.h, _ = r.BuildMux()
	_, after := p.call(k, "GET", "/api/collections/posts/records", "")
	if !strings.Contains(before, `"totalItems":0`) || strings.Contains(after, `"totalItems":1`) {
		t.Error("with ext/roles off, a token limited to content passes a rule that asks for posts:own or posts:all")
	}
}

func TestLimitCallAs(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	su := p.account("_superusers", "s@example.com")
	if err := mcp.For(p.app).AddEndpoint(mcp.Endpoint{Name: "as", Description: "x", Method: "GET", Path: "/api/files/x", Response: func(c *mcp.Call, _ *mcp.Response) (any, error) {
		cc, err := c.As(ed)
		if err != nil {
			return nil, err
		}
		own, _ := scopesv1.Can(c.App, c.Auth(), "posts:all")
		as, _ := scopesv1.Can(c.App, cc.Auth(), "posts:all")
		return map[string]any{"own": own, "as": as}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	s, _, err := p.tokens.Create(su, apitokens.CreateOptions{Name: "t", Scopes: []string{"media"}, Audience: "http://example.com/mcp"})
	if err != nil {
		t.Fatal(err)
	}
	_, b := p.call(s, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"as","arguments":{}}}`)
	if !strings.Contains(b, `\"as\":false`) && !strings.Contains(b, `"as":false`) {
		t.Errorf("Call.As drops the connection's limit from Auth(): %s", b)
	}
}

type userProxy struct{ core.BaseRecordProxy }

func TestLimitNames(t *testing.T) {
	p := newLimits(t, limitsHooks)
	plain := p.account("users", "p@example.com")
	_, list := p.call(p.session(plain), "GET", "/api/_c/api-tokens/v1/scopes", "")
	page, _ := p.consent(plain, "posts:all vals", "", nil)
	if _, b := p.call("", "GET", "/.well-known/oauth-authorization-server", ""); strings.Contains(b, "posts:") || !strings.Contains(b, "scopes_supported") {
		t.Errorf("the public metadata names the app's scopes: %s", b)
	}
	if strings.Contains(list, "Label of") || strings.Contains(page, "Label of") {
		t.Errorf("someone without a role sees the app's scopes: %s", list)
	}
}

func TestLimitContracts(t *testing.T) {
	p := newLimits(t, limitsHooks)
	scopesv1.Declare(p.app, "remote", scopesv1.Scope{Name: "remote:read@all", Label: "x"})
	if err := rolesv1.Contract.Must(p.app).Define(p.app, rolesv1.Setup{Roles: []rolesv1.Role{{Name: "ops", Scopes: []string{"remote:read@all", "remote:restart", "settings", "remote"}}}}); err != nil {
		t.Fatal(err)
	}
	u := p.account("users", "o@example.com", "ops")
	for _, x := range []struct {
		k, m, path string
		want       int
	}{
		{p.session(u), "GET", "/api/_c/remote/v1/status", 200},
		{p.token(u, "remote:read"), "GET", "/api/_c/remote/v1/status", 200},
		{p.token(u, "settings"), "GET", "/api/_c/remote/v1/status", 403},
		{p.session(u), "POST", "/api/_c/remote/v1/restart", 403},
		{p.token(u, "remote"), "POST", "/api/_c/remote/v1/restart", 403},
		{p.session(u), "GET", "/api/_c/settings/v1", 403},
		{p.token(u, "settings"), "GET", "/api/_c/settings/v1", 403},
	} {
		if code, b := p.call(x.k, x.m, x.path, ""); code != x.want {
			t.Errorf("%s %s: %d want %d %s", x.m, x.path, code, x.want, cut(b))
		}
	}
}

func TestLimitRace(t *testing.T) {
	p := newLimits(t, limitsHooks)
	ed := p.account("users", "e@example.com", "editor")
	p.rec("posts", map[string]any{"title": "a"})
	a, b, s := p.token(ed, "posts:own", "posts:all"), p.token(ed, "content"), p.session(ed)
	var wg sync.WaitGroup
	for i := 0; i < 60; i++ {
		for k, want := range map[string]string{a: `"totalItems":1`, b: `"totalItems":0`, s: `"totalItems":1`} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, body := p.call(k, "GET", "/api/collections/posts/records", ""); !strings.Contains(body, want) {
					t.Errorf("want %s: %s", want, cut(body))
				}
			}()
		}
	}
	wg.Wait()
}
