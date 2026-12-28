package billing_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/blood/bloodtest"

	"pocketone.dev/ext/billing"
)

// What blood/billing/store_tests.blood proves of the rules, checked on the real records, transactions and hooks.

func TestLogicIsBuilt(t *testing.T) { bloodtest.Fresh(t, billing.Wasm, "blood/billing") }

// sub is a subscription of the test's user, bought outside a checkout.
func (e *env) sub(id, price string, quantity int, status string) paymentsv1.Subscription {
	return paymentsv1.Subscription{ID: id, Price: price, Quantity: quantity, Status: status,
		Metadata: map[string]string{"owner": e.user.Id, "owner_collection": "users"}}
}

func (e *env) set(s paymentsv1.Subscription) {
	e.proc.mu.Lock()
	defer e.proc.mu.Unlock()
	e.proc.subs[s.ID] = s
}

func (e *env) changed(t *testing.T, id string) {
	t.Helper()
	if _, err := e.webhook(t, "fake", paymentsv1.Event{Kind: paymentsv1.SubscriptionChanged, About: paymentsv1.Ref{Kind: "subscription", ID: id}}); err != nil {
		t.Error(err)
	}
}

func (e *env) instances(t *testing.T) int {
	t.Helper()
	n, err := e.b.Entitlement(e.user.Collection().Id, e.user.Id, "instances")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ledger adds up the changes an app is told of.
func (e *env) ledger() func() int {
	var mu sync.Mutex
	sum := 0
	billingv1.OnItemChanged(e.app).BindFunc(func(ev *billingv1.ItemEvent) error {
		mu.Lock()
		sum += ev.EntitlementsAfter["instances"] - ev.EntitlementsBefore["instances"]
		mu.Unlock()
		return ev.Next()
	})
	return func() int { mu.Lock(); defer mu.Unlock(); return sum }
}

// A webhook that read the subscription before a change, and stores it after another webhook stored that change, must not
// win.
func TestOlderReadNeverWins(t *testing.T) {
	for _, first := range []string{"new item", "known item"} {
		t.Run(first, func(t *testing.T) {
			e := setup(t)
			e.set(e.sub("s", "sub_pro", 3, paymentsv1.Active))
			if first == "known item" {
				e.changed(t, "s")
			}
			e.proc.read = func(string) {
				e.proc.read = nil
				e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
				e.changed(t, "s")
			}
			e.changed(t, "s")
			if n := e.instances(t); n != 1 {
				t.Fatalf("%d instances, 1 is paid for", n)
			}
		})
	}
}

// The same for an owner's own change: the processor cancels, and a webhook with a newer state lands first.
func TestActionOverlapsWebhook(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	items, _ := e.b.Items(e.user.Collection().Id, e.user.Id)
	e.proc.acted = func() {
		e.set(e.sub("s", "sub_pro", 7, paymentsv1.Active))
		e.changed(t, "s")
	}
	it, err := e.api.Quantity(t.Context(), e.auth, billingv1.QuantityInput{Item: items[0].ID, Quantity: 2})
	if err != nil || it.Quantity != 7 {
		t.Fatalf("%+v %v", it, err)
	}
}

// Changes to two subscriptions of one owner, all at once: the changes the app was told of add up to what the owner has.
func TestChangesAddUp(t *testing.T) {
	e := setup(t)
	told := e.ledger()
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(w), 1))
			id := fmt.Sprint("s", w%2)
			for range 8 {
				e.set(e.sub(id, []string{"sub_pro", "sub_team"}[r.IntN(2)], 1+r.IntN(3), []string{paymentsv1.Active, paymentsv1.Ended}[r.IntN(2)]))
				// a webhook that keeps meeting the other's stores is refused, and the processor sends it again
				var err error
				for range 20 {
					if _, err = e.webhook(t, "fake", paymentsv1.Event{Kind: paymentsv1.SubscriptionChanged, About: paymentsv1.Ref{Kind: "subscription", ID: id}}); err == nil {
						break
					}
				}
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if n := e.instances(t); told() != n {
		t.Fatalf("told %d, has %d", told(), n)
	}
	if res, err := e.b.Reconcile(true); err != nil || len(res.Changed) != 0 {
		t.Fatalf("an item isn't what the processor has: %+v %v", res, err)
	}
}

// A cancelled subscription stops counting by the clock, moments before its processor says it ended: the app still
// learns of it.
func TestEndOfPeriodIsTold(t *testing.T) {
	e := setup(t)
	told := e.ledger()
	end := time.Now().Add(1500 * time.Millisecond)
	s := e.sub("s", "sub_pro", 2, paymentsv1.Cancelling)
	s.EndsAt = &end
	e.set(s)
	e.changed(t, "s")
	if told() != 2 {
		t.Fatalf("told %d", told())
	}
	time.Sleep(time.Until(end) + 10*time.Millisecond)
	if n := e.instances(t); n != 0 {
		t.Fatalf("%d after the end", n)
	}
	s.Status = paymentsv1.Ended
	e.set(s)
	for range 2 { // a second delivery changes nothing
		e.changed(t, "s")
		if told() != 0 {
			t.Fatalf("told of %d that ended", told())
		}
	}
}

// A missed webhook is corrected whatever it was about.
func TestReconcileCorrectsEverything(t *testing.T) {
	e := setup(t)
	renews := time.Now().Add(24 * time.Hour)
	s := e.sub("s", "sub_pro", 1, paymentsv1.Active)
	s.RenewsAt = &renews
	e.set(s)
	e.changed(t, "s")
	events := 0
	billingv1.OnItemChanged(e.app).BindFunc(func(ev *billingv1.ItemEvent) error { events++; return ev.Next() })
	if res, err := e.b.Reconcile(false); err != nil || res.Checked != 1 || len(res.Changed) != 0 || events != 0 {
		t.Fatalf("nothing changed: %+v %v, %d events", res, err, events)
	}
	s.Price = "sub_team"
	e.set(s)
	res, err := e.b.Reconcile(false)
	if err != nil || len(res.Changed) != 1 || res.Changed[0].Before != "active ×1, pro at sub_pro" || res.Changed[0].After != "active ×1, team at sub_team" {
		t.Fatalf("a new plan: %+v %v", res, err)
	}
	if n := e.instances(t); n != 5 {
		t.Fatalf("%d instances of team's 5", n)
	}
	later := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	s.RenewsAt = &later
	e.set(s)
	if res, err := e.b.Reconcile(false); err != nil || len(res.Changed) != 1 || !strings.HasSuffix(res.Changed[0].After, "renews 2030-01-02T03:04:05Z") {
		t.Fatalf("a new date: %+v %v", res, err)
	}
}

// One handler's error doesn't lose the buyer's claim email: the retry finds the item stored, and wouldn't send it.
func TestGuestToldDespiteAnotherHandler(t *testing.T) {
	e := setup(t)
	s, _ := e.b.Settings()
	s.PayFirst = true
	if err := e.b.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("a broken handler")
	billingv1.OnItemChanged(e.app).BindFunc(func(*billingv1.ItemEvent) error { return broken })
	guests := 0
	billingv1.OnGuestPurchase(e.app).BindFunc(func(g *billingv1.GuestEvent) error { guests++; return g.Next() })
	res, err := e.api.Checkout(t.Context(), extkit.Auth{}, billingv1.CheckoutInput{SKU: "pro", Email: "buyer@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	bought := paymentsv1.Subscription{ID: "s", Price: "sub_pro", Status: paymentsv1.Active, Reference: strings.TrimPrefix(res.URL, "https://pay.example/")}
	e.set(bought)
	_, err = e.b.Apply(t.Context(), e.proc, []paymentsv1.Event{{About: paymentsv1.Ref{Kind: "subscription", ID: "s"}}})
	if !errors.Is(err, broken) || guests != 1 {
		t.Fatalf("%v, %d guests", err, guests)
	}
}

// An app's own error comes back as it was, through the component and out of the transaction, which stored nothing.
func TestHandlerErrorStoresNothing(t *testing.T) {
	e := setup(t)
	broken := errors.New("can't place it")
	billingv1.OnUnmatched(e.app).BindFunc(func(*billingv1.UnmatchedEvent) error { return broken })
	s := e.sub("s", "sub_pro", 1, paymentsv1.Active)
	s.Metadata["owner_collection"] = "nope" // another program's
	e.set(s)
	_, err := e.b.Apply(t.Context(), e.proc, []paymentsv1.Event{{About: paymentsv1.Ref{Kind: "subscription", ID: "s"}}})
	if n, _ := e.app.CountRecords(billing.ItemsCollection); !errors.Is(err, broken) || n != 0 {
		t.Fatalf("%v, %d items", err, n)
	}
}

func TestRefusedMoneyInputs(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	items, _ := e.b.Items(e.user.Collection().Id, e.user.Id)
	id := items[0].ID
	bad := &extkit.Error{Code: "bad_request"}
	if _, err := e.api.Refund(t.Context(), extkit.Internal, billingv1.RefundInput{Item: id, Amount: -500}); !errors.Is(err, bad) || len(e.proc.refunds) != 0 {
		t.Errorf("a negative refund: %v, %+v", err, e.proc.refunds)
	}
	if _, err := e.api.Quantity(t.Context(), e.auth, billingv1.QuantityInput{Item: id, Quantity: 2, Proration: "later"}); !errors.Is(err, bad) {
		t.Errorf("an unknown proration: %v", err)
	}
	if _, err := e.api.Quantity(t.Context(), e.auth, billingv1.QuantityInput{Item: id}); !errors.Is(err, bad) {
		t.Errorf("no quantity: %v", err)
	}
	if n := e.instances(t); n != 1 {
		t.Errorf("%d instances", n)
	}
	for amount, partial := range map[int64]bool{0: false, 500: true} {
		e.proc.refunds = nil
		if _, err := e.api.Refund(t.Context(), extkit.Internal, billingv1.RefundInput{Item: id, Amount: amount, Currency: "usd"}); err != nil || (e.proc.refunds[0].Amount != nil) != partial {
			t.Errorf("refund %d: %v %+v", amount, err, e.proc.refunds)
		}
	}
}
