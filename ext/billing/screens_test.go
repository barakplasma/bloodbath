package billing_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"pocketone.dev/ext/billing"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	settingsv1 "pocketone.dev/ext/contracts/settings/v1"
)

// The Billing screens' script and their unpublished routes: superusers only, errors as extkit errors.
func TestScreens(t *testing.T) {
	proc := newFake("fake")
	proc.orders["o1"] = paymentsv1.Order{ID: "o1", Amount: paymentsv1.Money{Amount: 4900, Currency: "usd"}}
	item := func(app core.App, id, kind, external, processor string) {
		col, err := app.FindCollectionByNameOrId(billing.ItemsCollection)
		if err != nil {
			t.Fatal(err)
		}
		r := core.NewRecord(col)
		r.Load(map[string]any{"id": id, "owner_collection": "users", "owner": "u1", "processor": processor, "kind": kind,
			"external_id": external, "sku": "pro", "price": "sub_pro", "quantity": 3, "status": "active"})
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
	}
	factory := func(t testing.TB) *tests.TestApp {
		app := setup(t.(*testing.T), proc).app.(*tests.TestApp)
		item(app, "order0000000001", "order", "o1", "fake")
		item(app, "sub000000000001", "subscription", "s1", "fake")
		item(app, "grant0000000001", "manual", "", "")
		return app
	}
	app := factory(t)
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	token, err := su.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	auth := map[string]string{"Authorization": token}
	const price, refundable = "/api/_ext/billing/price", "/api/_ext/billing/refundable?item="
	for _, sc := range []tests.ApiScenario{
		{Name: "script", Method: http.MethodGet, URL: "/_/extensions.js", ExpectedStatus: 200, ExpectedContent: []string{`"#/billing/skus"`}},
		{Name: "a new price takes the SKU's checkouts", Method: http.MethodPost, URL: price, Headers: auth,
			Body: strings.NewReader(`{"processor":"fake","sku":"pro","price":" sub_new "}`), ExpectedStatus: 200,
			ExpectedContent: []string{`"price":"sub_new"`, `"sells":true`},
			AfterTestFunc: func(t testing.TB, _ *tests.TestApp, _ *http.Response) {
				if p, err := proc.PriceFor(t.Context(), paymentsv1.SKURef{SKU: "pro"}); err != nil || p.Price != "sub_new" {
					t.Fatalf("PriceFor = %v, %v", p, err)
				}
				if s, err := proc.SKUFor(t.Context(), paymentsv1.PriceRef{Price: "sub_pro"}); err != nil || s.SKU != "pro" {
					t.Fatalf("the old price is lost: %v, %v", s, err)
				}
			}},
		{Name: "another SKU's price", Method: http.MethodPost, URL: price, Headers: auth,
			Body: strings.NewReader(`{"processor":"fake","sku":"pro","price":"sub_team"}`), ExpectedStatus: 400,
			ExpectedContent: []string{"This is a price of team already."}},
		{Name: "no price", Method: http.MethodPost, URL: price, Headers: auth,
			Body: strings.NewReader(`{"processor":"fake","sku":"pro","price":" "}`), ExpectedStatus: 400,
			ExpectedContent: []string{`"bad_request"`}},
		{Name: "unknown SKU", Method: http.MethodPost, URL: price, Headers: auth,
			Body: strings.NewReader(`{"processor":"fake","sku":"nope","price":"x"}`), ExpectedStatus: 404,
			ExpectedContent: []string{`"code"`}},
		{Name: "unknown processor", Method: http.MethodPost, URL: price, Headers: auth,
			Body: strings.NewReader(`{"processor":"nope","sku":"pro","price":"x"}`), ExpectedStatus: 400,
			ExpectedContent: []string{"no payment processor named nope"}},
		{Name: "price as guest", Method: http.MethodPost, URL: price, ExpectedStatus: 401, ExpectedContent: []string{`"data":{}`}},
		{Name: "an order's refund is what was paid", Method: http.MethodGet, URL: refundable + "order0000000001", Headers: auth,
			ExpectedStatus: 200, ExpectedContent: []string{`"amount":4900`, `"currency":"usd"`, `"paid":true`}},
		{Name: "a subscription's is its price times its quantity", Method: http.MethodGet, URL: refundable + "sub000000000001", Headers: auth,
			ExpectedStatus: 200, ExpectedContent: []string{`"amount":3000`, `"paid":false`}},
		{Name: "a grant has none", Method: http.MethodGet, URL: refundable + "grant0000000001", Headers: auth,
			ExpectedStatus: 400, ExpectedContent: []string{`"bad_request"`}},
		{Name: "refundable as guest", Method: http.MethodGet, URL: refundable + "order0000000001",
			ExpectedStatus: 401, ExpectedContent: []string{`"data":{}`}},
	} {
		sc.TestAppFactory = factory
		sc.Test(t)
	}
}

// Billing's settings ask which processor takes checkouts only when there's a choice.
func TestProcessorChoice(t *testing.T) {
	for _, c := range []struct {
		procs []*fakeProc
		want  bool
	}{{[]*fakeProc{newFake("fake")}, false}, {[]*fakeProc{newFake("old"), newFake("new")}, true}} {
		app := setup(t, c.procs...).app
		// the section is added at bootstrap
		if err := app.OnBootstrap().Trigger(&core.BootstrapEvent{App: app}, func(*core.BootstrapEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		section, _ := settingsv1.SectionOf(app, billing.Name)
		got := slices.ContainsFunc(section.Info().Fields, func(f settingsv1.Field) bool { return f.Key == "checkoutProcessor" })
		if got != c.want {
			t.Errorf("%d processors: field shown = %v", len(c.procs), got)
		}
	}
}
