package scopes_test

import (
	"net/url"
	"slices"
	"testing"

	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/settings"
	"pocketone.dev/ext/superdash/superdashtest"
)

func TestSuperdash(t *testing.T) {
	const page = "/_/scopes/"
	s := superdashtest.New(t, nil, settings.New(), kv.New(), scopes.New())
	scopesv1.AddDefault(s.App, "billing", scopesv1.Default{Name: "owners", Who: "users", Grant: []string{"billing"}, Description: "Owners <manage> their own."})
	super := s.SignedIn(devusers.SuperuserEmail)
	rows := func() map[string]scopesv1.Row {
		t.Helper()
		policy, _ := scopesv1.Contract.Of(s.App)
		all, err := policy.Rows(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]scopesv1.Row{}
		for _, r := range all {
			out[r.ID] = r
		}
		return out
	}

	const text = page + "text"
	off := func(id string) url.Values { return url.Values{"off": {"row:" + id}} }
	s.Page(page, super, 200, []string{"superusers can always do everything", "<strong>users</strong>", "<strong>billing</strong>", "Owners &lt;manage&gt; their own. From the billing extension.", `aria-checked="true"`}, []string{"<manage>", `href="/_/roles"`})
	withRoles := superdashtest.New(t, nil, settings.New(), kv.New(), scopes.New(), roles.New())
	withRoles.Page(page, withRoles.SignedIn(devusers.SuperuserEmail), 200, []string{`<a href="/_/roles">a role</a>`}, nil)

	// a switch works at once, and only for a row there is
	s.Saved(s.Do("POST", page, off("billing.owners"), super))
	if rows()["billing.owners"].Enabled {
		t.Fatal("still on")
	}
	s.Page(page, super, 200, []string{`aria-checked="false"`, `name="on" value="row:billing.owners"`}, nil)
	if res := s.Do("POST", page, off("nope"), super); res.StatusCode != 404 {
		t.Errorf("a row that isn't there: %d", res.StatusCode)
	}

	// adding one with the form: a scope from the list, or others by name
	if err := scopesv1.DeclareApp(s.App, "test", scopesv1.Scope{Name: "notes", Label: "Edit <notes>", For: []string{"users"}}); err != nil {
		t.Fatal(err)
	}
	s.Page(page+"new", super, 200, []string{`<option value="notes" data-about="">Edit &lt;notes&gt;</option>`}, []string{"<notes>"})
	s.Page(page, super, 200, []string{"From the app&#39;s code.", `name="off" value="row:for.notes.users"`}, nil)
	s.Saved(s.Do("POST", page, off("for.notes.users"), super))
	if rows()["for.notes.users"].Enabled {
		t.Fatal("the app's own is still on")
	}
	s.Saved(s.Do("POST", page+"new", s.Form(page+"new", super).With("who", "*", "scope", "notes", "reach", ""), super))
	if r := rows()["settings.1"]; r.Who != "*" || !slices.Equal(r.Grant, []string{"notes"}) {
		t.Fatalf("saved %+v", r)
	}
	s.Saved(s.Do("POST", page+"1/remove", s.Form(page+"1/remove", super).Values, super))
	add := s.Form(page+"new", super)
	add.Set("scope", "-")
	s.Saved(s.Do("POST", page+"new", add.With("who", "users", "where", "verified = true", "grants", "billing:refunds\r\nbilling:read@all"), super))
	got := rows()
	if r := got["settings.1"]; got["billing.owners"].Enabled || r.Who != "users" || r.Where != "verified = true" || !slices.Equal(r.Grant, []string{"billing:refunds", "billing:read@all"}) {
		t.Fatalf("saved %+v", got)
	}
	s.Page(page, super, 200, []string{"<code>verified = true</code>", "everyone's data", page + "1/remove"}, nil)
	for _, c := range [][]string{
		{"needs one collection", "who", "*", "where", "verified = true", "grants", "billing"},
		{"can&#39;t have =&gt;", "who", "users", "where", "id = '=> *@all'", "grants", "billing"},
		{"Choose what they may use", "who", "users", "grants", " , "},
		{"Where &#34;nope = 1&#34;", "who", "users", "where", "nope = 1", "grants", "billing"},
		{"Superusers already hold everything", "who", "_superusers", "grants", "billing"},
		{"a scope is lower-case", "who", "users", "grants", "<B>"},
	} {
		s.Refused(s.Do("POST", page+"new", add.With(c[1:]...), super), c[0])
	}
	if len(rows()) != len(got) {
		t.Fatal("a refused row was saved")
	}

	// changing it, unless it's another one by now
	edit := s.Form(page+"1", super)
	if edit.Values.Get("where") != "verified = true" || edit.Values.Get("grants") != "billing:refunds\r\nbilling:read@all" {
		t.Fatalf("the form has %v", edit.Values)
	}
	asked := s.Form(page+"1/remove", super)
	s.Saved(s.Do("POST", page+"1", edit.With("grants", "billing:refunds"), super))
	if r := rows()["settings.1"]; r.Where != "verified = true" || !slices.Equal(r.Grant, []string{"billing:refunds"}) {
		t.Fatalf("changed to %+v", r)
	}
	s.Refused(s.Do("POST", page+"1", edit.Values, super), "Someone else changed this")
	s.Refused(s.Do("POST", page+"1/remove", asked.Values, super), "Someone else changed this")

	// as text
	old := s.Form(text, super)
	s.Saved(s.Do("POST", text, old.With("rows", "users where verified = true => billing:refunds\r\n* => llm:usage"), super))
	if got = rows(); got["billing.owners"].Enabled || got["settings.2"].Who != "*" {
		t.Fatalf("saved %+v", got)
	}
	s.Refused(s.Do("POST", text, old.With("rows", ""), super), "Someone else changed this")
	const bad = "nobody => <b>billing"
	again := s.Refused(s.Do("POST", text, s.Form(text, super).With("rows", bad), super), "nobody")
	if typed := superdashtest.ReadForm(t, again).Values.Get("rows"); typed != bad {
		t.Fatalf("typed %q, shown %q", bad, typed)
	}

	s.Page(page+"1/remove", super, 200, []string{"verified = true =&gt; billing:refunds"}, nil)
	s.Saved(s.Do("POST", page+"1/remove", s.Form(page+"1/remove", super).Values, super))
	if got = rows(); got["settings.1"].Who != "*" || got["settings.2"].Who != "" {
		t.Fatalf("removed the wrong one: %+v", got)
	}
	user := s.SignedIn(devusers.UserEmail)
	for _, at := range []string{page, page + "new", page + "1", page + "1/remove", text} {
		s.Page(at, user, 404, nil, nil)
		if res := s.Do("POST", at, url.Values{"rows": {"* => *@all"}, "on": {"row:billing.owners"}}, user); res.StatusCode != 404 {
			t.Errorf("a user's post to %s: %d", at, res.StatusCode)
		}
	}
	s.Page(page+"9", super, 404, nil, nil)
}
