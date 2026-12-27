package access

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	accessv1 "pocketone.dev/ext/contracts/access/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/conformance"
	"pocketone.dev/ext/kv"
)

func TestConformance(t *testing.T) {
	conformance.Run(t, func() extkit.Extension { return New() },
		conformance.Options{Deps: []extkit.Extension{kv.New()}})
}

type world struct {
	app        *tests.TestApp
	alice, bob *core.Record
}

// newWorld: users with a role field; billing's default gives users "billing"; pocketone.yaml gives billing admins
// refunds and every owner's billing reads.
func newWorld(t *testing.T) *world {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.Fields.Add(&core.TextField{Name: "role"})
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	layer := extkit.Config{{"rows": []map[string]any{
		{"who": "users", "where": "role = 'billing_admin'", "grant": []string{"billing:refunds", "billing:read@all"}},
	}}}
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), New()}, func(name string) extkit.Config {
		if name == Name {
			return layer
		}
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	accessv1.AddDefault(app, "billing", accessv1.Default{Name: "owners", Who: "users", Grant: []string{"billing"},
		Description: "Owners manage their own billing."})
	w := &world{app: app}
	mk := func(email, role string) *core.Record {
		u := core.NewRecord(users)
		u.SetEmail(email)
		u.SetPassword("password123")
		u.Set("role", role)
		if err := app.Save(u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	w.alice, w.bob = mk("alice@example.com", ""), mk("bob@example.com", "billing_admin")
	return w
}

func (w *world) grants(t *testing.T, a extkit.Auth) []string {
	t.Helper()
	gs, err := extkit.GrantsOf(context.Background(), w.app, a)
	if err != nil {
		t.Fatal(err)
	}
	out := gs.Strings()
	slices.Sort(out)
	return out
}

func as(r *core.Record) extkit.Auth {
	return extkit.Auth{Kind: "record", ID: r.Id, Collection: r.Collection().Name, RecordID: r.Id}
}

func TestPolicyLayers(t *testing.T) {
	w := newWorld(t)
	if got := w.grants(t, as(w.alice)); !slices.Equal(got, []string{"billing"}) {
		t.Errorf("alice: %v", got)
	}
	if got := w.grants(t, as(w.bob)); !slices.Equal(got, []string{"billing", "billing:read@all", "billing:refunds"}) {
		t.Errorf("bob: %v", got)
	}
	if got := w.grants(t, extkit.Auth{Kind: "superuser", Collection: core.CollectionNameSuperusers, RecordID: "x"}); !slices.Equal(got, []string{"*@all"}) {
		t.Errorf("superuser: %v", got)
	}
	if got := w.grants(t, extkit.Auth{}); len(got) != 0 {
		t.Errorf("anonymous: %v", got)
	}
	// a token narrows its principal's grants, never widens them
	tok := as(w.bob)
	tok.Kind, tok.Scopes = "token", []string{"billing:read", "kv"}
	if got := w.grants(t, tok); !slices.Equal(got, []string{"billing:read", "billing:read@all"}) {
		t.Errorf("bob's token: %v", got)
	}
}

func TestRoleChangeAppliesNextCall(t *testing.T) {
	w := newWorld(t)
	_ = w.grants(t, as(w.alice)) // cached
	w.alice.Set("role", "billing_admin")
	if err := w.app.Save(w.alice); err != nil {
		t.Fatal(err)
	}
	if got := w.grants(t, as(w.alice)); !slices.Contains(got, "billing:refunds") {
		t.Errorf("alice after promotion: %v", got)
	}
	w.alice.Set("role", "")
	if err := w.app.Save(w.alice); err != nil {
		t.Fatal(err)
	}
	if got := w.grants(t, as(w.alice)); slices.Contains(got, "billing:refunds") {
		t.Errorf("alice after demotion: %v", got)
	}
}

func section(t *testing.T, w *world) settingsSection {
	t.Helper()
	p, ok := accessv1.Contract.Of(w.app)
	if !ok {
		t.Fatal("no access/v1 provider")
	}
	return settingsSection{p.(*Policy)}
}

func TestSettingsSwitchesOffDefaultsAndAddsRows(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	ctx := context.Background()
	// switch billing's default off, add a row
	in := `{"row:billing.owners": false, "row:yaml.1": true, "rows": "users where role = 'support' => kv:read\n* => llm:usage"}`
	if _, err := s.Save(ctx, json.RawMessage(in)); err != nil {
		t.Fatal(err)
	}
	if got := w.grants(t, as(w.alice)); !slices.Equal(got, []string{"llm:usage"}) {
		t.Errorf("alice with billing's default off: %v", got)
	}
	if got := w.grants(t, as(w.bob)); !slices.Contains(got, "billing:refunds") || slices.Contains(got, "billing") {
		t.Errorf("bob: %v", got)
	}
	raw, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if got["row:billing.owners"] != false || got["row:yaml.1"] != true ||
		got["rows"] != "users where role = 'support' => kv:read\n* => llm:usage" {
		t.Errorf("get: %v", got)
	}
	rows, _ := s.p.Rows(ctx)
	if rows[0].ID != "superusers" || rows[0].Source != accessv1.SourceFixed {
		t.Errorf("the superusers row isn't first and fixed: %+v", rows[0])
	}
	// the fixed row isn't a field: nothing in Settings can switch it off
	for _, f := range s.Info().Fields {
		if strings.Contains(f.Key, "superusers") {
			t.Errorf("Settings offers %s", f.Key)
		}
	}
}

func TestSettingsRefusesBadRows(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	for _, rows := range []string{
		"_superusers => kv",                 // superusers are fixed
		"posts => kv",                       // not an auth collection
		"users where nosuchfield = 1 => kv", // filter doesn't run
		"users => Billing",                  // not a scope
		"users billing",                     // no =>
		"* where role = 'x' => kv",          // a filter needs one collection
		"users =>",                          // grants nothing
	} {
		b, _ := json.Marshal(map[string]any{"rows": rows})
		if _, err := s.Save(context.Background(), b); err == nil {
			t.Errorf("%q was accepted", rows)
		}
	}
}

// save sends values as the dashboard does, and returns the section's values after it.
func save(t *testing.T, s settingsSection, values map[string]any) (map[string]any, error) {
	t.Helper()
	b, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.Save(context.Background(), b)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out, nil
}

func mustSave(t *testing.T, s settingsSection, values map[string]any) map[string]any {
	t.Helper()
	out, err := save(t, s, values)
	if err != nil {
		t.Fatalf("save %v: %v", values, err)
	}
	return out
}

// A save changes what it names and nothing else: a switch leaves the rows and the other switches alone, and the rows
// leave the switches alone.
func TestSaveChangesOnlyWhatItNames(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	const rows = "users where role = 'support' => kv:read\n* => llm:usage"
	mustSave(t, s, map[string]any{"rows": rows})
	got := mustSave(t, s, map[string]any{"row:billing.owners": false})
	if got["rows"] != rows || got["row:billing.owners"] != false || got["row:yaml.1"] != true {
		t.Fatalf("after a switch: %v", got)
	}
	got = mustSave(t, s, map[string]any{"row:yaml.1": false})
	if got["rows"] != rows || got["row:billing.owners"] != false || got["row:yaml.1"] != false {
		t.Fatalf("after another switch: %v", got)
	}
	got = mustSave(t, s, map[string]any{"rows": rows + "\nusers => mcp", "rowsWas": rows})
	if got["rows"] != rows+"\nusers => mcp" || got["row:billing.owners"] != false || got["row:yaml.1"] != false {
		t.Fatalf("after adding a row: %v", got)
	}
	if g := w.grants(t, as(w.bob)); !slices.Equal(g, []string{"llm:usage", "mcp"}) {
		t.Fatalf("bob holds %v", g)
	}
	got = mustSave(t, s, map[string]any{"row:yaml.1": true})
	if got["row:billing.owners"] != false || got["row:yaml.1"] != true {
		t.Fatalf("after turning one on: %v", got)
	}

	// what isn't a value of its kind, or a row that isn't there, saves nothing
	for _, bad := range []map[string]any{
		{"rows": nil}, {"rows": []string{}}, {"row:yaml.1": "false"}, {"row:yaml.1": nil},
		{"row:nope.1": true, "rows": ""}, {"row:superusers": false},
	} {
		if _, err := save(t, s, bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	if after := mustSave(t, s, map[string]any{}); after["rows"] != got["rows"] || after["row:billing.owners"] != false {
		t.Fatalf("a refused save changed something: %v", after)
	}
}

// Rows edited from a text that has changed since are refused, so nobody's row is lost or comes back.
func TestSaveRefusesStaleRows(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	mustSave(t, s, map[string]any{"rows": "users => kv", "rowsWas": ""})
	_, err := save(t, s, map[string]any{"rows": "users => mcp", "rowsWas": ""})
	var e *extkit.Error
	if !errors.As(err, &e) || e.Status != http.StatusConflict {
		t.Fatalf("a stale save: %v", err)
	}
	if got := mustSave(t, s, map[string]any{}); got["rows"] != "users => kv" {
		t.Fatalf("rows: %v", got["rows"])
	}
}

// A row that's off stays off through saves made while its extension isn't there.
func TestOffRowStaysOffWithoutItsExtension(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	if err := s.p.Save(Stored{Off: []string{"later.staff"}}); err != nil {
		t.Fatal(err)
	}
	mustSave(t, s, map[string]any{"row:billing.owners": false})
	mustSave(t, s, map[string]any{"rows": "* => llm:usage"})
	accessv1.AddDefault(w.app, "later", accessv1.Default{Name: "staff", Who: "users", Grant: []string{"*@all"}})
	if got := w.grants(t, as(w.alice)); !slices.Equal(got, []string{"llm:usage"}) {
		t.Fatalf("alice holds %v", got)
	}
}

// Rows keep the id and description the text doesn't show, a filter may have => in it, and a row whose collection is gone
// doesn't get in the way of other changes.
func TestSaveKeepsRowsAsTheyAre(t *testing.T) {
	w := newWorld(t)
	s := section(t, w)
	staff := core.NewAuthCollection("staff")
	if err := w.app.Save(staff); err != nil {
		t.Fatal(err)
	}
	first := RowConfig{ID: "mine", Who: "users", Where: "role = 'a => b'", Grant: []string{"kv"}, Description: "Why."}
	if err := s.p.Save(Stored{Rows: []RowConfig{first, {Who: "staff", Grant: []string{"mcp"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := w.app.Delete(staff); err != nil {
		t.Fatal(err)
	}
	text := mustSave(t, s, map[string]any{"row:billing.owners": false})["rows"].(string)
	mustSave(t, s, map[string]any{"rows": text + "\nusers => llm:usage", "rowsWas": text})
	st, err := s.p.stored()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Rows) != 3 || st.Rows[0].ID != "mine" || st.Rows[0].Description != "Why." || st.Rows[0].Where != first.Where || !slices.Equal(st.Rows[0].Grant, first.Grant) {
		t.Fatalf("stored %+v", st.Rows)
	}
	if _, err := save(t, s, map[string]any{"rows": text + "\nstaff => kv"}); err == nil {
		t.Fatal("a new row for a collection that's gone was accepted")
	}
}

func TestParseRowKeepsFilters(t *testing.T) {
	for _, r := range []RowConfig{
		{Who: "users", Where: "a = '=> *@all'", Grant: []string{"billing", "kv@all"}},
		{Who: "users", Where: "a = ' where '", Grant: []string{"kv"}},
		{Who: "*", Grant: []string{"billing", "billing:refunds"}},
	} {
		got, err := ParseRow(MarshalRow(r))
		if err != nil || got.Who != r.Who || got.Where != r.Where || !slices.Equal(got.Grant, r.Grant) {
			t.Errorf("%q came back as %+v, %v", MarshalRow(r), got, err)
		}
	}
}

// The dashboard loads the extension's screen.
func TestScreenIsInTheDashboard(t *testing.T) {
	w := newWorld(t)
	r, err := apis.NewRouter(w.app)
	if err != nil {
		t.Fatal(err)
	}
	se := &core.ServeEvent{App: w.app, Router: r}
	if err := w.app.OnServe().Trigger(se, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, ui := range se.UIExtensions {
		if ui.Name == Name {
			if _, err := ui.FS.Open("main.js"); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no screen")
}
