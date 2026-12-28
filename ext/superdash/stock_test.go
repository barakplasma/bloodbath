package superdash_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/superdash"
	"pocketone.dev/ext/superdash/superdashtest"
)

// what PocketBase's dashboard is told to show an account
type shown struct {
	Superdash bool
	Settings  map[string]map[string]any
	Account   struct{ Name, Type, Email string }
	Folders   []string
	Menu      []struct {
		Label, Icon string
		Tabs        []struct{ Label, Href string }
	}
	Collections []struct {
		Name   string
		Fields []map[string]any
		Can    map[string]bool
	}
}

func (s shown) names() string {
	var names []string
	for _, c := range s.Collections {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

// In PocketBase's dashboard an app's user has the collections that their roles and the API rules leave them, and learns
// nothing else about the app.
func TestStockForUsers(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, kv.New(), scopes.New(), roles.New())
	may := func(p string) string { return `@request.auth.scopes ?= "` + p + `"` }
	add := func(name string, list, create, update, del *string) {
		t.Helper()
		c := core.NewBaseCollection(name)
		c.Fields.Add(&core.TextField{Name: "title"}, &core.TextField{Name: "author"}, &core.TextField{Name: "secret", Hidden: true})
		c.ListRule, c.CreateRule, c.UpdateRule, c.DeleteRule = list, create, update, del
		if err := s.App.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	str := types.Pointer[string]
	if err := rolesv1.Contract.Must(s.App).Define(s.App, rolesv1.Setup{
		Roles:       []rolesv1.Role{{Name: "editor", Label: "Editor", Scopes: []string{"blog:edit"}}},
		Collections: []string{"users"},
	}); err != nil {
		t.Fatal(err)
	}
	add("t_posts", str(may("blog:edit")), str(may("blog:edit")+` && author = @request.auth.id`), str(`title = "a || b" && `+may("blog:edit")), str(may("blog:delete")))
	add("t_either", str(may("blog:edit")+" || author = @request.auth.id"), nil, nil, nil)
	add("t_public", str(""), str(`@request.context = "oauth2"`), nil, nil)
	add("t_private", nil, nil, nil, nil)
	add("t_staff", str(`@request.auth.collectionName = "staff" && title != ""`), nil, nil, nil)

	partners := core.NewAuthCollection("t_partners")
	partners.ListRule, partners.CreateRule = str("id = @request.auth.id"), str("")
	if err := s.App.Save(partners); err != nil {
		t.Fatal(err)
	}
	users := s.Collection("users")
	users.ListRule = str("id = @request.auth.id")
	if err := s.App.Save(users); err != nil {
		t.Fatal(err)
	}

	user := auth(t, s, "users", devusers.UserEmail)
	see := func() (out shown, raw string) {
		t.Helper()
		res := s.Do("POST", superdash.SwitchPath, url.Values{}, user)
		raw = s.Body(res)
		if err := json.Unmarshal([]byte(raw), &out); err != nil || res.StatusCode != 200 || out.Superdash {
			t.Fatalf("%d %s %v", res.StatusCode, raw, err)
		}
		return out, raw
	}
	ours := func(s shown) string {
		return strings.Join(slices.DeleteFunc(strings.Fields(s.names()), func(n string) bool { return !strings.HasPrefix(n, "t_") }), " ")
	}

	before, _ := see()
	if !strings.Contains(before.names(), "users") {
		t.Errorf("without the account's own collection: %q", before.names())
	}
	if a := before.Account; a.Name != devusers.UserEmail || a.Type != "users" || a.Email != devusers.UserEmail {
		t.Errorf("without a name or a role, the account is shown as %+v", a)
	}
	if got := ours(before); got != "t_either t_public" {
		t.Errorf("without a role: %q", got)
	}
	rec, err := s.App.FindAuthRecordByEmail("users", devusers.UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("name", "Edie <E>")
	if err := s.App.Save(rec); err != nil {
		t.Fatal(err)
	}
	if err := rolesv1.Contract.Must(s.App).Assign(s.App, rec, []string{"editor"}); err != nil {
		t.Fatal(err)
	}
	now, raw := see()
	if a := now.Account; a.Name != "Edie <E>" || a.Type != "Editor" || a.Email != devusers.UserEmail {
		t.Errorf("an editor is shown as %+v", a)
	}
	if got := ours(now); got != "t_either t_posts t_public" {
		t.Errorf("as an editor: %q", got)
	}
	for _, c := range now.Collections {
		if c.Name == "t_public" && c.Can["create"] {
			t.Error("a rule for signing in with OAuth2 lets the dashboard add records")
		}
		if c.Name != "t_posts" {
			continue
		}
		if !c.Can["create"] || !c.Can["update"] || c.Can["delete"] {
			t.Errorf("an editor can %v", c.Can)
		}
	}
	if len(now.Menu)+len(now.Folders) > 0 {
		t.Errorf("without pages for users, the menu has %v and the folders are %v", now.Menu, now.Folders)
	}
	for _, private := range []string{"secret", "Rule", "blog:delete", "t_private", "t_staff", "_superusers", "smtp", "tokenKey", "authToken"} {
		if strings.Contains(raw, private) {
			t.Errorf("it tells about %q:\n%s", private, raw)
		}
	}

	// whose accounts can sign in is asked before anyone has
	if got := s.Body(s.Do("POST", superdash.SwitchPath, url.Values{"ask": {"sign-in"}}, nil)); !strings.Contains(got, `"signIn":["users"]`) {
		t.Errorf("who can sign in: %s", got)
	}
	// and the Roles screen's question is for superusers
	const access = "/api/_ext/superdash/access"
	super := auth(t, s, core.CollectionNameSuperusers, devusers.SuperuserEmail)
	if res := s.Do("POST", access, url.Values{"collection": {"users"}, "on": {"false"}}, user); res.StatusCode != http.StatusForbidden {
		t.Errorf("a user changes who can sign in: %d", res.StatusCode)
	}
	if res := s.Do("POST", access, url.Values{"collection": {"_superusers"}, "on": {"false"}}, super); res.StatusCode != http.StatusBadRequest {
		t.Errorf("superusers as a collection to let in: %d", res.StatusCode)
	}
	if res := s.Do("GET", access, nil, user); res.StatusCode != http.StatusForbidden {
		t.Errorf("a user asks who can sign in: %d", res.StatusCode)
	}
	s.Write("shop/index.ets", "Orders")
	s.Write("shop/+superdash.ts", `export default { menu: [{ heading: 'Shop', tabs: [{ label: 'Orders' }] }], scopes: { 'shop:refund': 'Refund orders' } }`)
	if res := s.Do("GET", access, nil, super); res.StatusCode != 200 {
		t.Errorf("a superuser: %d", res.StatusCode)
	} else if got := s.Body(res); !strings.Contains(got, `"signIn":["users"]`) {
		t.Errorf("who can sign in: %s", got)
	}
	// that declared what the page names
	if res := s.Do("GET", "/api/_ext/roles/scopes", nil, super); !strings.Contains(s.Body(res), `"label":"Refund orders"`) {
		t.Error("the Roles screen doesn't have the page's scope")
	}
	if res := s.Do("GET", "/api/_ext/roles/scopes", nil, user); res.StatusCode != http.StatusForbidden {
		t.Errorf("a user asks for the scopes: %d", res.StatusCode)
	}

	// the app's pages are in its menu as they are in Superdash's, by the same +superdash.ts
	s.Write("blog/index.ets", "Posts")
	s.Write("blog/+superdash.ts", `export default { menu: [{ heading: 'Blog', icon: 'pen-line', tabs: [{ label: 'Posts' }, { label: 'Drafts', path: 'drafts' }] }], scopes: { 'blog:edit': 'Edit' } }`)
	now, raw = see()
	if len(now.Menu) != 1 || now.Menu[0].Label != "Blog" || !strings.HasPrefix(now.Menu[0].Icon, "<svg xmlns=") || !slices.Equal(now.Folders, []string{"blog"}) {
		t.Errorf("an editor's menu: %s", raw)
	} else if tabs := now.Menu[0].Tabs; len(tabs) != 2 || tabs[0].Href != "/_/blog/" || tabs[1].Href != "/_/blog/drafts" || tabs[1].Label != "Drafts" {
		t.Errorf("an editor's tabs: %v", tabs)
	}
	// a superuser's has everything, asked for apart from the choice of dashboard
	if got := s.Body(s.Do("POST", superdash.SwitchPath, url.Values{"ask": {"menu"}}, super)); !strings.Contains(got, `"/_/blog/drafts"`) || !strings.Contains(got, `"/_/shop/"`) || strings.Contains(got, `"collections":`) {
		t.Errorf("a superuser's menu: %s", got)
	}
	if got := s.Body(s.Do("POST", superdash.SwitchPath, url.Values{}, super)); strings.Contains(got, `"menu"`) {
		t.Errorf("a superuser's choice comes with a menu: %s", got)
	}
	if home := s.Body(s.Do("GET", "/_/", nil, s.SignedIn(devusers.UserEmail))); !strings.Contains(home, "<strong>Edie &lt;E&gt;</strong><small>Editor</small>") {
		t.Errorf("Superdash shows an editor otherwise:\n%s", home)
	}
	// at its own address there's nothing
	if res := s.Do("GET", "/_/classic", nil, s.SignedIn(devusers.SuperuserEmail)); res.StatusCode != http.StatusNotFound {
		t.Errorf("/_/classic: %d", res.StatusCode)
	}
	if res := s.Do("POST", access, url.Values{"collection": {"users"}, "on": {"false"}}, super); res.StatusCode != http.StatusNoContent {
		t.Errorf("a superuser stops users: %d", res.StatusCode)
	}
	if res := s.Do("POST", superdash.SwitchPath, url.Values{}, user); res.StatusCode != http.StatusForbidden {
		t.Errorf("a user after that: %d", res.StatusCode)
	}
}
