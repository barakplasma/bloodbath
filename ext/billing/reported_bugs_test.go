package billing_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/billing"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"
)

// Billing bugs 1 to 7 of pull request 23, reported by barakplasma. Several tests are adapted from that pull request's
// money_test.go.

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
	if _, err := e.webhook(t, "fake", paymentsv1.Event{Kind: paymentsv1.SubscriptionChanged,
		About: paymentsv1.Ref{Kind: "subscription", ID: id}}); err != nil {
		t.Fatal(err)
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

// told adds up the changes in instances that OnItemChanged reports.
func (e *env) told() *int {
	sum := 0
	billingv1.OnItemChanged(e.app).BindFunc(func(ev *billingv1.ItemEvent) error {
		sum += ev.EntitlementsAfter["instances"] - ev.EntitlementsBefore["instances"]
		return ev.Next()
	})
	return &sum
}

// 1: a webhook reads 3 seats, the subscription drops to 1 and that webhook is stored, then the first one stores its 3.
func TestReported01OlderReadOverwritesNewer(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 3, paymentsv1.Active))
	e.changed(t, "s")
	e.proc.read = func(string) {
		e.proc.read = nil
		e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
		e.changed(t, "s")
	}
	e.changed(t, "s")
	if n := e.instances(t); n != 1 {
		t.Fatalf("%d instances stored, 1 is paid for", n)
	}
}

// 1, for an action: another change is stored while the processor answers a quantity change. The change is made there
// once, and the item ends as the processor has it.
func TestReported01ActionIsNotRepeated(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	calls := 0
	e.proc.acted = func() {
		calls++
		e.set(e.sub("s", "sub_team", 2, paymentsv1.Active))
		e.changed(t, "s")
	}
	items, _ := e.b.Items(e.user.Collection().Id, e.user.Id)
	it, err := e.api.Quantity(t.Context(), e.auth, billingv1.QuantityInput{Item: items[0].ID, Quantity: 3})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || it.SKU != "team" || it.Quantity != 2 {
		t.Fatalf("%d calls; the item is %s ×%d, the processor has team ×2", calls, it.SKU, it.Quantity)
	}
}

// 2: a cancelled subscription's period runs out, then the processor's "ended" webhook arrives.
func TestReported02EndOfPaidPeriodIsReported(t *testing.T) {
	e := setup(t)
	told := e.told()
	end := time.Now().Add(1500 * time.Millisecond)
	s := e.sub("s", "sub_pro", 2, paymentsv1.Cancelling)
	s.EndsAt = &end
	e.set(s)
	e.changed(t, "s")
	if *told != 2 {
		t.Fatalf("the purchase reported %d instances, want 2", *told)
	}
	time.Sleep(time.Until(end) + 10*time.Millisecond)
	s.Status = paymentsv1.Ended
	e.set(s)
	e.changed(t, "s")
	if n := e.instances(t); n != 0 || *told != 0 {
		t.Fatalf("the owner has %d instances; the reported changes add up to %d", n, *told)
	}
}

// 3: a second subscription is stored after the first one's transaction commits and before its "after" is read.
func TestReported03OverlappingChangesAddUp(t *testing.T) {
	e := setup(t)
	told := e.told()
	e.set(e.sub("a", "sub_pro", 1, paymentsv1.Active))
	e.set(e.sub("b", "sub_pro", 1, paymentsv1.Active))
	first := true
	e.app.OnRecordAfterCreateSuccess(billing.ItemsCollection).BindFunc(func(ev *core.RecordEvent) error {
		if first {
			first = false
			e.changed(t, "b")
		}
		return ev.Next()
	})
	e.changed(t, "a")
	if n := e.instances(t); n != 2 || *told != n {
		t.Fatalf("the owner has %d instances; the reported changes add up to %d", n, *told)
	}
}

// 4: the webhook for a change was missed; the daily compare should correct the item.
func TestReported04ReconcileSeesPlanAndDate(t *testing.T) {
	e := setup(t)
	renews := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	s := e.sub("s", "sub_pro", 1, paymentsv1.Active)
	s.RenewsAt = &renews
	e.set(s)
	e.changed(t, "s")
	t.Run("plan", func(t *testing.T) {
		s.Price = "sub_team"
		e.set(s)
		res, err := e.b.Reconcile(false)
		if err != nil {
			t.Fatal(err)
		}
		if n := e.instances(t); len(res.Changed) != 1 || n != 5 {
			t.Fatalf("%d items changed, %d instances; team gives 5", len(res.Changed), n)
		}
	})
	t.Run("renewal date", func(t *testing.T) {
		later := renews.AddDate(0, 1, 0)
		s.RenewsAt = &later
		e.set(s)
		if _, err := e.b.Reconcile(false); err != nil {
			t.Fatal(err)
		}
		items, err := e.b.Items(e.user.Collection().Id, e.user.Id)
		if err != nil || len(items) != 1 || items[0].RenewsAt == nil {
			t.Fatalf("%+v %v", items, err)
		}
		if !items[0].RenewsAt.Equal(later) {
			t.Fatalf("renews %s, the processor says %s", items[0].RenewsAt, later)
		}
	})
}

// 5: an OnItemChanged handler fails once; the processor sends the webhook again.
func TestReported05GuestPurchaseSurvivesFailingHandler(t *testing.T) {
	e := setup(t)
	st, err := e.b.Settings()
	if err != nil {
		t.Fatal(err)
	}
	st.PayFirst = true
	if err := e.b.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	fail := true
	billingv1.OnItemChanged(e.app).BindFunc(func(ev *billingv1.ItemEvent) error {
		if fail {
			fail = false
			return errors.New("a handler failed")
		}
		return ev.Next()
	})
	guests := 0
	billingv1.OnGuestPurchase(e.app).BindFunc(func(g *billingv1.GuestEvent) error { guests++; return g.Next() })
	res, err := e.api.Checkout(t.Context(), extkit.Auth{}, billingv1.CheckoutInput{SKU: "pro", Email: "buyer@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	e.set(paymentsv1.Subscription{ID: "s", Price: "sub_pro", Quantity: 1, Status: paymentsv1.Active,
		Email: "buyer@example.com", Reference: strings.TrimPrefix(res.URL, "https://pay.example/")})
	ev := paymentsv1.Event{Kind: paymentsv1.CheckoutCompleted, About: paymentsv1.Ref{Kind: "subscription", ID: "s"}}
	if _, err := e.webhook(t, "fake", ev); err == nil {
		t.Fatal("the failing handler didn't fail the webhook")
	}
	e.changed(t, "s") // sent again
	if n := e.instances(t); n != 1 || guests != 1 {
		t.Fatalf("%d instances; OnGuestPurchase ran %d times, want 1", n, guests)
	}
}

// 6: a negative amount must not reach the processor as a full refund.
func TestReported06NegativeRefundIsRefused(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	items, _ := e.b.Items(e.user.Collection().Id, e.user.Id)
	_, err := e.api.Refund(t.Context(), extkit.Internal, billingv1.RefundInput{Item: items[0].ID, Amount: -500, Currency: "usd"})
	if len(e.proc.refunds) != 0 {
		t.Fatalf("the processor was asked for a refund (in full: %v), err %v", e.proc.refunds[0].Amount == nil, err)
	}
	if err == nil {
		t.Fatal("no error")
	}
}

// 7: an unknown proration must not change the subscription.
func TestReported07UnknownProrationIsRefused(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	items, _ := e.b.Items(e.user.Collection().Id, e.user.Id)
	_, qerr := e.api.Quantity(t.Context(), e.auth, billingv1.QuantityInput{Item: items[0].ID, Quantity: 2, Proration: "later"})
	_, perr := e.api.Plan(t.Context(), e.auth, billingv1.PlanInput{Item: items[0].ID, SKU: "team", Proration: "later"})
	if qerr == nil || perr == nil {
		t.Fatalf("accepted: quantity error %v, plan error %v", qerr, perr)
	}
}
