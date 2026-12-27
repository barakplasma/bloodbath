package roles_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/superdash"
	"pocketone.dev/ext/superdash/superdashtest"
)

const (
	rolesPage  = "/_/roles"
	peoplePage = rolesPage + "/people"
	onPage     = peoplePage + "/collections"
	addPerson  = peoplePage + "/new?collection=users"
)

// newsletter is an extension with a scope.
type newsletter struct{}

func (newsletter) Name() string { return "newsletter" }
func (newsletter) Register(app core.App, _ extkit.Config) error {
	scopesv1.Declare(app, "newsletter", scopesv1.Scope{Name: "newsletter:send", Label: "Send <it>", Description: "Send a newsletter to everyone."})
	return nil
}

func rolesSite(t *testing.T, layers extkit.Config, setup rolesv1.Setup) *superdashtest.Site {
	t.Helper()
	s := superdashtest.New(t, layers, kv.New(), scopes.New(), newsletter{}, roles.New())
	if err := rolesv1.Contract.Must(s.App).Define(s.App, setup); err != nil {
		t.Fatal(err)
	}
	return s
}

// blogPages declare the scopes of the roles in blog.
func blogPages(s *superdashtest.Site) {
	s.Write("blog/index.ets", "the blog")
	s.Write("blog/+superdash.ts", "export default { menu: [{ heading: 'Blog', tabs: [{ label: 'Posts' }] }], scopes: { posts: 'Edit posts', pages: 'Edit pages' } }")
}

var blog = rolesv1.Setup{
	Roles: []rolesv1.Role{
		{Name: "admin", Label: "Admin", Description: "Runs the site.", Scopes: []string{"posts", "pages"}},
		{Name: "editor", Label: "Editor", Scopes: []string{"posts"}},
	},
	Collections: []string{"users"},
}

func find(t *testing.T, s *superdashtest.Site, collection, name string) *core.Record {
	t.Helper()
	r, err := s.App.FindFirstRecordByData(collection, "name", name)
	if err != nil {
		t.Fatalf("%s %s: %v", collection, name, err)
	}
	return r
}

func byEmail(t *testing.T, s *superdashtest.Site, email string) *core.Record {
	t.Helper()
	r, err := s.App.FindAuthRecordByEmail("users", email)
	if err != nil {
		t.Fatalf("%s: %v", email, err)
	}
	return r
}

// with is a form's values with one input's changed, which can have several.
func with(f *superdashtest.Form, name string, values ...string) url.Values {
	v := f.With()
	v[name] = values
	return v
}

func TestSuperdashRoles(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, blog)
	blogPages(s)
	super := s.SignedIn(devusers.SuperuserEmail)
	editor, admin := find(t, s, roles.RolesCollection, "editor"), find(t, s, roles.RolesCollection, "admin")
	at := rolesPage + "/" + editor.Id

	s.Page(rolesPage, super, 200, []string{at + `">Editor</a>`, "Edit posts", "Edit pages", "Runs the site.", rolesPage + "/new", at + "/delete", `href="/_/scopes">Scopes</a>`},
		[]string{"No roles yet", "not in use", "undefined"})

	// a new one: scopes by group, with their words
	add := s.Form(rolesPage+"/new", super)
	s.Page(rolesPage+"/new", super, 200, []string{"<legend>Blog</legend>", "<legend>Newsletter</legend>", "Edit posts", "Send &lt;it&gt;", "Send a newsletter to everyone."}, []string{"Send <it>", "undefined"})
	post := func(to string, v url.Values) *http.Response { t.Helper(); return s.Do("POST", to, v, super) }
	added := with(add, "scopes", "posts", "newsletter:send")
	added.Set("label", "Shop Mánager")
	added.Set("description", "Runs the <shop>.")
	s.Saved(post(rolesPage+"/new", added))
	made := find(t, s, roles.RolesCollection, "shop-manager")
	if made.GetString("label") != "Shop Mánager" || !slices.Equal(made.GetStringSlice("scopes"), []string{"posts", "newsletter:send"}) {
		t.Fatalf("made %v", made.PublicExport())
	}
	s.Page(rolesPage, super, 200, []string{"Runs the &lt;shop&gt;."}, []string{"<shop>"})

	// refused, at the input, with what was typed
	for _, c := range []struct{ label, name, input, why string }{
		{"Editor", "", "label", "a role called editor already"},
		{"Another", "editor", "name", "a role called editor already"},
		{"", "", "label", "Give the role a name"},
		{"日本", "", "name", "a to z"},
		{"3D", "", "name", "a to z"},
		{"Fine", "Not Fine", "name", "lowercase"},
	} {
		v := with(add, "scopes", "pages")
		v.Set("label", c.label)
		v.Set("name", c.name)
		v.Set("description", "Typed <before>")
		page := s.Refused(post(rolesPage+"/new", v), c.why)
		again := superdashtest.ReadForm(t, page).Values
		if !strings.Contains(page, `id="`+c.input+`-error"`) || again.Get("label") != c.label || again.Get("name") != c.name || again.Get("description") != "Typed <before>" || !slices.Equal(again["scopes"], []string{"pages"}) {
			t.Errorf("%q %q: the form came back with %v", c.label, c.name, again)
		}
	}

	// changing one; its code name stays
	edit := s.Form(at, super)
	v := with(edit, "scopes", "pages")
	v.Set("label", "Page editor")
	v.Set("name", "renamed")
	s.Saved(post(at, v))
	if r := find(t, s, roles.RolesCollection, "editor"); r.GetString("label") != "Page editor" || !slices.Equal(r.GetStringSlice("scopes"), []string{"pages"}) {
		t.Fatalf("changed to %v", r.PublicExport())
	}
	s.Refused(post(at, edit.With("label", "Older")), "Someone else changed this")
	s.Refused(post(at, s.Form(at, super).With("label", "")), `id="label-error"`)
	s.Saved(post(at, with(s.Form(at, super), "scopes"))) // none
	s.Page(rolesPage, super, 200, []string{"Nothing yet"}, nil)

	// deleting says who loses it
	s.Page(at+"/delete", super, 200, []string{"Nobody has it"}, nil)
	user := byEmail(t, s, devusers.UserEmail)
	if err := rolesv1.Contract.Must(s.App).Assign(s.App, user, []string{"admin", "editor"}); err != nil {
		t.Fatal(err)
	}
	s.Page(at+"/delete", super, 200, []string{"1 person in users", "loses"}, []string{"Nobody has it"})
	s.Page(rolesPage, super, 200, []string{peoplePage + "?collection=users&amp;role=" + editor.Id + `">1</a>`}, nil)
	s.Saved(post(at+"/delete", nil))
	if got := s.Record("users", user.Id).GetStringSlice("roles"); !slices.Equal(got, []string{admin.Id}) {
		t.Errorf("the person has %v", got)
	}
	s.Page(at, super, 404, nil, nil)
	s.Page(at+"/delete", super, 404, nil, nil)
}

// Pages name scopes, which open them and are in the list as long as the page is there.
func TestSuperdashPageScopes(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, rolesv1.Setup{Collections: []string{"users"}, Roles: []rolesv1.Role{{Name: "writer", Label: "Writer"}}})
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)
	r, account := rolesv1.Contract.Must(s.App), byEmail(t, s, devusers.UserEmail)
	at := rolesPage + "/" + find(t, s, roles.RolesCollection, "writer").Id
	s.Write("blog/index.ets", "the posts <%= $scopes.can(ctx.auth, 'blog:create') ? 'may write' : 'may read' %>")
	s.Write("blog/+superdash.ts", `export default { menu: [{ heading: 'Blog', tabs: [{ label: 'Posts' }] }], scopes: { 'blog:create': 'Write <new> posts', 'blog:edit_own': { label: 'Edit posts', description: 'Only <their> own.' } } }`)
	s.Write("shared/+superdash.ts", "export default { scopes: ['blog:create', 'newsletter:send'] }")
	s.Write("shared/index.ets", "shared")
	s.Write("mine/+superdash.ts", "export default { scopes: ['blog:create'], allow: () => false }")
	s.Write("mine/index.ets", "mine")
	s.Write("broken/+superdash.ts", "throw new Error('broken')")

	// listed as they are now, under the page's name in the sidebar
	s.Page(at, super, 200, []string{"<legend>Blog</legend>", "Write &lt;new&gt; posts", "blog:edit_own", "Only &lt;their&gt; own.", "Send &lt;it&gt;"}, []string{"Not in use", "undefined", "which nothing declares"})
	if err := r.Assign(s.App, account, []string{"writer"}); err != nil {
		t.Fatal(err)
	}
	s.Page("/_/blog", user, 404, nil, []string{"the posts"})

	// any one of them opens the page
	save := func(names ...string) {
		t.Helper()
		s.Saved(s.Do("POST", at, with(s.Form(at, super), "scopes", names...), super))
	}
	save("blog:edit_own")
	s.Page("/_/blog", user, 200, []string{"the posts may read", ">Blog</a>"}, []string{">Settings</a>"})
	s.Page("/_/shared", user, 404, nil, nil)
	save("blog:edit_own", "blog:create")
	s.Page("/_/blog", user, 200, []string{"may write"}, nil)
	s.Page("/_/shared", user, 200, nil, nil)
	s.Page("/_/mine", user, 404, nil, nil) // allow decides instead
	s.Page("/_/mine", super, 404, nil, nil)
	save("blog:edit_own")
	s.Page("/_/shared", user, 404, nil, nil)

	// a change to the page shows at once; a name that's gone stays in the role
	s.Write("shared/+superdash.ts", "export default {}")
	s.Write("blog/+superdash.ts", "export default { menu: [{ heading: 'Blog', tabs: [{ label: 'Posts' }] }], scopes: { 'blog:create': 'Write posts' } }")
	s.Page(at, super, 200, []string{"Write posts", "blog:edit_own", "Not in use"}, nil)
	s.Page(rolesPage, super, 200, []string{"blog:edit_own <small>(not in use)</small>"}, nil)
	s.Page("/_/blog", user, 404, nil, nil)
	save() // and out
	s.Page(at, super, 200, nil, []string{`value="blog:edit_own"`})

	// a role from a migration can have one that no page names yet
	if err := r.Define(s.App, rolesv1.Setup{Roles: []rolesv1.Role{{Name: "seeded", Scopes: []string{"notes:write"}}}}); err != nil {
		t.Fatal(err)
	}
	seeded := rolesPage + "/" + find(t, s, roles.RolesCollection, "seeded").Id
	s.Page(seeded, super, 200, []string{"notes:write", "Not in use"}, nil)
	s.Write("notes/index.ets", "the notes")
	s.Write("notes/+superdash.ts", "export default { scopes: { 'notes:write': 'Write notes' } }")
	if err := r.Assign(s.App, account, []string{"seeded"}); err != nil {
		t.Fatal(err)
	}
	s.Page("/_/notes", user, 200, []string{"the notes"}, nil)
	s.Page(seeded, super, 200, []string{"Write notes"}, []string{"Not in use"})

	// a page can name what a hook declares, without words of its own
	s.Write("hooked/index.ets", "hooked")
	s.Write("hooked/+superdash.ts", "export default { scopes: ['hook:run'] }")
	s.Page(at, super, 200, []string{"hooked/+superdash.ts", "hook:run", "which nothing declares"}, nil)
	if err := scopesv1.DeclareApp(s.App, "hooks", scopesv1.Scope{Name: "hook:run", Label: "Run <it>", Group: "Hooks"}); err != nil {
		t.Fatal(err)
	}
	s.Page(at, super, 200, []string{"<legend>Hooks</legend>", "Run &lt;it&gt;"}, []string{"which nothing declares"})
	s.Page("/_/hooked", user, 404, nil, nil)
	save("hook:run")
	if err := r.Assign(s.App, account, []string{"writer"}); err != nil {
		t.Fatal(err)
	}
	s.Page("/_/hooked", user, 200, []string{"hooked"}, nil)

	// one that's declared already is an error, which says where, and only superusers see it
	for text, why := range map[string][]string{
		"{ 'blog:create': 'Again' }":      {"blog:create", "declared twice", "blog/+superdash.ts", "hooked/+superdash.ts"},
		"{ 'newsletter:send': 'Mine' }":   {"newsletter:send", "the newsletter extension", "hooked/+superdash.ts"},
		"{ 'hook:run': 'Mine' }":          {"hook:run", "declared twice", "hooked/+superdash.ts"},
		"{ 'Bad Name': 'Mine' }":          {"Bad Name", "a scope&#39;s name"},
		"{ 'hook:other': { label: '' } }": {"hook:other", "no label"},
	} {
		s.Write("hooked/+superdash.ts", "export default { scopes: "+text+" }")
		s.Page(rolesPage, super, 409, why, nil)
		s.Page("/_/notes", user, 404, nil, nil) // their role is writer now
	}
	s.Write("hooked/+superdash.ts", "export default {}")
	s.Page(rolesPage, super, 200, nil, nil)
}

// A scope whose extension is off stays in the roles that have it, unless someone unticks it.
func TestSuperdashNotInUse(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, blog)
	blogPages(s)
	super := s.SignedIn(devusers.SuperuserEmail)
	editor := find(t, s, roles.RolesCollection, "editor")
	editor.Set("scopes", []string{"posts", "shop:orders"})
	if err := s.App.Save(editor); err != nil {
		t.Fatal(err)
	}
	at := rolesPage + "/" + editor.Id
	s.Page(rolesPage, super, 200, []string{"shop:orders <small>(not in use)</small>"}, nil)
	s.Page(at, super, 200, []string{"shop:orders", "Not in use"}, nil)
	s.Page(rolesPage+"/new", super, 200, nil, []string{"shop:orders"}) // nothing to gain from it
	s.Page(rolesPage+"/"+find(t, s, roles.RolesCollection, "admin").Id, super, 200, nil, []string{"shop:orders"})

	f := s.Form(at, super)
	s.Saved(s.Do("POST", at, with(f, "scopes", append(f.Values["scopes"], "pages")...), super))
	if got := find(t, s, roles.RolesCollection, "editor").GetStringSlice("scopes"); !slices.Contains(got, "shop:orders") || len(got) != 3 {
		t.Errorf("saved %v, without shop:orders", got)
	}
	s.Saved(s.Do("POST", at, with(s.Form(at, super), "scopes", "posts"), super))
	if got := find(t, s, roles.RolesCollection, "editor").GetStringSlice("scopes"); !slices.Equal(got, []string{"posts"}) {
		t.Errorf("unticked, it's still in %v", got)
	}
}

func TestSuperdashPeople(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, blog)
	blogPages(s)
	super := s.SignedIn(devusers.SuperuserEmail)
	editor, admin := find(t, s, roles.RolesCollection, "editor"), find(t, s, roles.RolesCollection, "admin")
	s.Page(peoplePage, super, 200, []string{devusers.UserEmail, "No role", "in users"}, []string{"sign in to this dashboard", "undefined"})

	const secret = "a-Secret-of-9"
	add := s.Form(addPerson, super)
	person := func(email, name, password string, has ...string) *http.Response {
		t.Helper()
		v := with(add, "roles", has...)
		v.Set("email", email)
		v.Set("name", name)
		v.Set("password", password)
		return s.Do("POST", addPerson, v, super)
	}
	res := person("ada@example.com", "Ada <A>", secret, admin.Id)
	if to := res.Header.Get("Location"); strings.Contains(to, secret) {
		t.Errorf("the password is in the address %s", to)
	}
	s.Saved(res)
	s.Page(peoplePage, superdashtest.After(super, res), 200, []string{"Added ada@example.com as Admin.", "Ada &lt;A&gt;"}, []string{secret, "<A>"})
	ada := byEmail(t, s, "ada@example.com")
	if !ada.ValidatePassword(secret) || !slices.Equal(ada.GetStringSlice("roles"), []string{admin.Id}) || ada.GetString("name") != "Ada <A>" {
		t.Fatalf("added %v", ada.PublicExport())
	}
	// and signs in, with what the role allows
	res = s.Do("POST", superdash.LoginPath, url.Values{"identity": {"ada@example.com"}, "password": {secret}}, nil)
	if res.Header.Get("Location") != superdash.HomePath {
		t.Error("Ada can't sign in")
	}
	if can, err := scopesv1.Can(s.App, ada, "pages"); !can || err != nil {
		t.Errorf("Ada can't edit pages: %v", err)
	}

	// refused, at the input, with what was typed but the password
	for _, c := range []struct{ email, password, input, why string }{
		{"ADA@example.com", secret, "email", "has this email already"},
		{"bad", secret, "email", "valid email"},
		{"", secret, "email", "Type an email"},
		{"new@example.com", "s-h-o-r", "password", "at least 8 characters"},
		{"new@example.com", "", "password", "Choose a password"},
	} {
		page := s.Refused(person(c.email, "Someone", c.password, editor.Id, admin.Id), c.why)
		again := superdashtest.ReadForm(t, page).Values
		if !strings.Contains(page, `id="`+c.input+`-error"`) || again.Get("email") != c.email || again.Get("name") != "Someone" || len(again["roles"]) != 2 || again.Get("password") != "" {
			t.Errorf("%q %q: the form came back with %v", c.email, c.password, again)
		}
		if c.password != "" && strings.Contains(page, c.password) {
			t.Errorf("%q: the password is on the page", c.email)
		}
	}
	if _, err := s.App.FindAuthRecordByEmail("users", "new@example.com"); err == nil {
		t.Error("a refused person was added")
	}
	var logged int
	if err := s.App.AuxDB().Select("count(*)").From("_logs").Where(dbx.Or(dbx.Like("data", secret), dbx.Like("message", secret))).Row(&logged); err != nil || logged > 0 {
		t.Errorf("the password is in %d logs, %v", logged, err)
	}

	// finding people
	s.Page(peoplePage+"?collection=users&q=ada", super, 200, []string{"ada@example.com", "1 person"}, []string{devusers.UserEmail})
	s.Page(peoplePage+"?collection=users&q=%3CA%3E", super, 200, []string{"ada@example.com"}, nil) // by name
	s.Page(peoplePage+"?collection=users&role="+admin.Id, super, 200, []string{"ada@example.com"}, []string{devusers.UserEmail})
	s.Page(peoplePage+"?collection=users&role="+editor.Id, super, 200, []string{"Nobody matches", "Show everyone"}, nil)
	s.Page(peoplePage+"?collection=nope", super, 404, nil, nil)

	// their roles
	at := peoplePage + "/users/" + ada.Id
	f := s.Form(at, super)
	s.Saved(s.Do("POST", at, with(f, "roles", editor.Id, admin.Id, "nope"), super))
	if got := s.Record("users", ada.Id).GetStringSlice("roles"); len(got) != 2 {
		t.Errorf("Ada has %v", got)
	}
	s.Refused(s.Do("POST", at, f.With(), super), "Someone else changed this")
	s.Saved(s.Do("POST", at, with(s.Form(at, super), "roles"), super)) // none
	if got := s.Record("users", ada.Id); len(got.GetStringSlice("roles")) != 0 || !got.ValidatePassword(secret) {
		t.Errorf("Ada has %v", got.GetStringSlice("roles"))
	}
	for _, p := range []string{peoplePage + "/users/nope", peoplePage + "/_superusers/" + ada.Id, peoplePage + "/nope/" + ada.Id, peoplePage + "/new?collection=_superusers", peoplePage + "/new"} {
		s.Page(p, super, 404, nil, nil)
		if res := s.Do("POST", p, url.Values{"email": {"x@example.com"}, "password": {secret}}, super); res.StatusCode != 404 {
			t.Errorf("a post to %s: %d", p, res.StatusCode)
		}
	}
}

// A collection where only accounts with a confirmed email sign in, and with a required field the form doesn't have.
func TestSuperdashPeopleOfOtherCollections(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, extkit.Config{{"collections": []string{"users"}}}, blog)
	super := s.SignedIn(devusers.SuperuserEmail)
	verified := "verified = true"
	c := core.NewAuthCollection("staff")
	c.AuthRule = &verified
	c.Fields.Add(&core.TextField{Name: "phone", Required: true})
	if err := s.App.Save(c); err != nil {
		t.Fatal(err)
	}
	own := core.NewAuthCollection("members")
	own.Fields.Add(&core.TextField{Name: "roles"})
	if err := s.App.Save(own); err != nil {
		t.Fatal(err)
	}

	// turning roles on: once, and not over a field of the app's own
	s.Page(onPage, super, 200, []string{`value="staff"`, "another field called roles"}, []string{`value="users"`, `value="members"`, `value="_superusers"`})
	for _, name := range []string{"users", "members", "_superusers", "nope", ""} {
		if res := s.Do("POST", onPage, url.Values{"collection": {name}}, super); res.StatusCode != 404 {
			t.Errorf("turning roles on for %q: %d", name, res.StatusCode)
		}
	}
	s.Saved(s.Do("POST", onPage, url.Values{"collection": {"staff"}}, super))
	if f, ok := s.Collection("staff").Fields.GetByName("roles").(*core.RelationField); !ok || !f.Hidden {
		t.Fatal("staff has no hidden roles field")
	}

	// two collections now, and staff can't sign in to the dashboard
	const staff = peoplePage + "?collection=staff"
	s.Page(peoplePage, super, 200, []string{staff, peoplePage + "?collection=users"}, nil)
	s.Page(staff, super, 200, []string{"No people yet", "sign in to this dashboard", `href="/_/collections/staff/sign-in"`}, []string{devusers.UserEmail})
	s.Page(peoplePage+"?collection=users", super, 200, []string{devusers.UserEmail}, []string{"sign in to this dashboard"})

	const add = peoplePage + "/new?collection=staff"
	f := s.Form(add, super)
	if f.Values.Get("verified") != "on" || f.Values.Has("name") {
		t.Errorf("the form has %v", f.Values)
	}
	v := f.With("email", "sam@example.com", "password", "longenough")
	page := s.Refused(s.Do("POST", add, v, super), "phone: ")
	if !strings.Contains(page, "/_/collections/staff/records/new") {
		t.Error("it doesn't say where else to add them")
	}
	c = s.Collection("staff")
	c.Fields.RemoveByName("phone")
	if err := s.App.Save(c); err != nil {
		t.Fatal(err)
	}
	s.Saved(s.Do("POST", add, v, super))
	sam, err := s.App.FindAuthRecordByEmail("staff", "sam@example.com")
	if err != nil || !sam.Verified() {
		t.Fatalf("Sam isn't confirmed: %v", err)
	}

	// collections aren't changed while the app is locked
	settings := s.App.Settings()
	settings.Meta.HideControls = true
	if err := s.App.Save(settings); err != nil {
		t.Fatal(err)
	}
	if err := s.App.Save(core.NewAuthCollection("late")); err != nil {
		t.Fatal(err)
	}
	s.Page(onPage, super, 200, []string{"be changed here now", "late"}, []string{`value="late"`})
	if res := s.Do("POST", onPage, url.Values{"collection": {"late"}}, super); res.StatusCode != 404 {
		t.Errorf("turning roles on in a locked app: %d", res.StatusCode)
	}
}

func TestSuperdashEmpty(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, rolesv1.Setup{})
	super := s.SignedIn(devusers.SuperuserEmail)
	s.Page(rolesPage, super, 200, []string{"No roles yet", rolesPage + "/new"}, nil)
	s.Page(peoplePage, super, 200, []string{"No collection has roles yet", onPage}, []string{"Add person"})
	s.Page(onPage, super, 200, []string{`value="users"`}, nil)
	s.Saved(s.Do("POST", onPage, url.Values{"collection": {"users"}}, super))
	s.Page(addPerson, super, 200, []string{"There are no roles to give yet"}, []string{"<legend>Roles"})
}

// Nobody but a superuser: not the pages, and not their forms.
func TestSuperdashSuperusersOnly(t *testing.T) {
	t.Parallel()
	s := rolesSite(t, nil, blog)
	blogPages(s)
	user, admin := byEmail(t, s, devusers.UserEmail), find(t, s, roles.RolesCollection, "admin")
	if err := rolesv1.Contract.Must(s.App).Assign(s.App, user, []string{"editor"}); err != nil {
		t.Fatal(err)
	}
	if err := s.App.Save(core.NewAuthCollection("late")); err != nil {
		t.Fatal(err)
	}
	super, staff := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)
	me := peoplePage + "/users/" + user.Id
	forged := map[string]url.Values{
		rolesPage:                              nil,
		peoplePage:                             nil,
		rolesPage + "/new":                     {"label": {"Forged"}},
		rolesPage + "/" + admin.Id:             s.Form(rolesPage+"/"+admin.Id, super).With("label", "Forged"),
		rolesPage + "/" + admin.Id + "/delete": {},
		addPerson:                              {"email": {"forged@example.com"}, "password": {"longenough"}, "roles": {admin.Id}},
		me:                                     with(s.Form(me, super), "roles", admin.Id),
		onPage:                                 {"collection": {"late"}},
	}
	unchanged := func(who string) {
		t.Helper()
		if n, _ := s.App.CountRecords(roles.RolesCollection); n != 2 {
			t.Errorf("%s: %d roles", who, n)
		}
		if l := find(t, s, roles.RolesCollection, "admin").GetString("label"); l != "Admin" {
			t.Errorf("%s: the role is called %s", who, l)
		}
		if got := s.Record("users", user.Id).GetStringSlice("roles"); len(got) != 1 || got[0] == admin.Id {
			t.Errorf("%s: the user has %v", who, got)
		}
		if _, err := s.App.FindAuthRecordByEmail("users", "forged@example.com"); err == nil {
			t.Errorf("%s: a person was added", who)
		}
		if s.Collection("late").Fields.GetByName("roles") != nil {
			t.Errorf("%s: roles were turned on", who)
		}
	}
	for at, form := range forged {
		s.Page(at, super, 200, nil, nil)
		s.Page(at, staff, 404, nil, []string{"Admin"})
		s.Page(at, nil, 401, []string{`name="password"`}, []string{"Runs the site"})
		if form == nil {
			continue
		}
		if res := s.Do("POST", at, form, staff); res.StatusCode != 404 {
			t.Errorf("a post to %s by an account with a role: %d", at, res.StatusCode)
		}
		if res := s.Do("POST", at, form, nil); res.StatusCode != 401 {
			t.Errorf("a post to %s signed out: %d", at, res.StatusCode)
		}
	}
	unchanged("not a superuser")

	// a superuser's browser, sent here by a form on another site
	for at, form := range forged {
		if form == nil {
			continue
		}
		for name, value := range map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"} {
			res := s.Do("POST", at, form, func(r *http.Request) { super(r); r.Header.Set(name, value) })
			if body := s.Body(res); res.StatusCode != 403 || !strings.Contains(body, "another site") {
				t.Errorf("a post to %s with %s %s: %d %s", at, name, value, res.StatusCode, body)
			}
		}
	}
	unchanged("another site")
	s.Page(superdash.HomePath, staff, 200, nil, []string{peoplePage})
}
