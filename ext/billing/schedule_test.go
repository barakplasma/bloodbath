package billing_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"

	"pocketone.dev/ext/billing"
)

// handler is a webhook's handler or a reconcile, stopped each time it has read the purchase.
type handler struct {
	run     func() error
	started bool
	done    bool
	read    int // how many changes there were when it last read the purchase
	goOn    chan struct{}
	paused  chan bool // whether it ended
}

// schedules are the orders of the letters in s, each once.
func schedules(s string) []string {
	if s == "" {
		return []string{""}
	}
	var out []string
	for i := range s {
		if strings.IndexByte(s, s[i]) == i {
			for _, rest := range schedules(s[:i] + s[i+1:]) {
				out = append(out, s[i:i+1]+rest)
			}
		}
	}
	return out
}

// Billing's own steps, records and transactions in every order of a few handlers (A, B: webhooks', R: the reconcile)
// and changes at the processor (C): blood/billing/store_tests.blood proves the same for any number, but writes those
// steps by hand.
func TestSchedules(t *testing.T) {
	short := slices.Concat(schedules("AABBCC"), schedules("AARRCC"))
	long := schedules("AABBRRCC")
	r := rand.New(rand.NewPCG(1, 1))
	r.Shuffle(len(long), func(i, j int) { long[i], long[j] = long[j], long[i] })
	all := slices.Concat(short, long[:300])
	const parts = 4
	for part := range parts {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			e := setup(t)
			told := e.ledger()
			checked := 0
			for i := part; i < len(all); i += parts {
				for _, known := range []bool{true, false} {
					if e.schedule(t, all[i], known, told) {
						checked++
					}
					if t.Failed() {
						return
					}
				}
			}
			if checked < len(all)/parts {
				t.Errorf("only %d schedules had a handler that read the last change", checked)
			}
		})
	}
}

// schedule runs one order of steps and reports whether a handler saw the last change, so that the item must have it.
func (e *env) schedule(t *testing.T, steps string, known bool, told func() int) bool {
	t.Helper()
	// back to what it was: a reconcile between the two sees nothing to correct
	states := []paymentsv1.Subscription{e.sub("s", "sub_pro", 1, paymentsv1.Active), e.sub("s", "sub_pro", 3, paymentsv1.Active),
		e.sub("s", "sub_pro", 1, paymentsv1.Active)}
	e.proc.read = nil
	e.set(states[0])
	if known {
		e.changed(t, "s")
	}
	before := told() - e.instances(t)

	changes := 0
	var now *handler // the one running; the others wait
	e.proc.read = func(string) {
		h := now
		h.read = changes
		h.paused <- false
		<-h.goOn
	}
	webhook := func() error {
		_, err := e.b.Apply(t.Context(), e.proc, []paymentsv1.Event{{Kind: paymentsv1.SubscriptionChanged, About: paymentsv1.Ref{Kind: "subscription", ID: "s"}}})
		return err
	}
	handlers := map[rune]*handler{'A': {run: webhook}, 'B': {run: webhook}, 'R': {run: func() error { _, err := e.b.Reconcile(false); return err }}}
	step := func(h *handler) {
		if h.done {
			return
		}
		now = h
		if !h.started {
			h.started, h.read, h.goOn, h.paused = true, -1, make(chan struct{}), make(chan bool)
			go func() {
				if err := h.run(); err != nil {
					t.Error(steps, err)
				}
				h.paused <- true
			}()
		} else {
			h.goOn <- struct{}{}
		}
		select {
		case h.done = <-h.paused:
		case <-time.After(20 * time.Second):
			t.Fatal(steps, ": a handler hangs")
		}
	}
	for _, s := range steps {
		if s == 'C' {
			changes++
			e.set(states[changes])
		} else {
			step(handlers[s])
		}
	}
	seen := false
	for _, s := range "ABR" {
		for h := handlers[s]; h.started && !h.done; {
			step(h)
		}
		seen = seen || handlers[s].started && handlers[s].read == changes
	}
	has := e.instances(t)
	if want := states[changes].Quantity; seen && has != want {
		t.Errorf("%s (known %v): %d instances, %d are paid for", steps, known, has, want)
	}
	if got := told() - before; got != has {
		t.Errorf("%s (known %v): told of %d instances, has %d", steps, known, got, has)
	}
	items, err := e.app.FindAllRecords(billing.ItemsCollection)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range items {
		if err := e.app.Delete(rec); err != nil {
			t.Fatal(err)
		}
	}
	return seen
}

// Two stores in one millisecond, and one after the clock was set back, still give the item a version of its own.
func TestVersionsGrow(t *testing.T) {
	e := setup(t)
	e.set(e.sub("s", "sub_pro", 1, paymentsv1.Active))
	e.changed(t, "s")
	items, err := e.app.FindAllRecords(billing.ItemsCollection)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	ahead := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	at, err := types.ParseDateTime(ahead)
	if err != nil {
		t.Fatal(err)
	}
	items[0].SetRaw("updated", at)
	if err := e.app.Save(items[0]); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if _, err := e.api.Sync(t.Context(), extkit.Internal, billingv1.ItemRef{Item: items[0].Id}); err != nil {
			t.Fatal(err)
		}
		rec, err := e.app.FindRecordById(billing.ItemsCollection, items[0].Id)
		if want := ahead.Add(time.Duration(i+1) * time.Millisecond); err != nil || !rec.GetDateTime("updated").Time().Equal(want) {
			t.Fatalf("stored at %v, want %v (%v)", rec.GetDateTime("updated"), want, err)
		}
	}
}
