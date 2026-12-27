package billing

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/blood"
)

//go:generate go run pocketone.dev/ext/extkit/blood/build blood/billing

//go:embed blood/billing/billing.wasm
var billingWasm []byte

// What Billing decides is in blood/: money (what counts, what a purchase makes of an item) and billing (storing one,
// and which checkouts, changes and refunds are allowed). Go keeps the records, hooks and processors. The types here have
// the JSON names of the Blood ones; times are Unix milliseconds, 0 for none.

// Decisions that need no records: blood/billing/checks.blood.
var (
	rules = blood.New("billing", billingWasm)

	activeAt      = blood.Func[itemsAt, []bool](rules, "active")
	tally         = blood.Func[holdingAt, billingv1.Entitlements](rules, "tally")
	compare       = blood.Func[compared, difference](rules, "compare")
	checkoutTerms = blood.Func[asked, terms](rules, "checkout_terms")
	allow         = blood.Func[itemChange, string](rules, "allow") // gives the proration
	partialRefund = blood.Func[refunded, bool](rules, "refund")
	priceProblem  = blood.Func[priced, string](rules, "price_problem")
)

// Stores, each inside the transaction of its ctx (see [Billing.change]): blood/billing/store.blood.
var (
	ledger = blood.New("billing", billingWasm,
		blood.Host("item", hostItem), blood.Host("checkout", hostCheckout), blood.Host("owner", hostOwner),
		blood.Host("owner_by_email", hostOwnerByEmail), blood.Host("new_owner", hostNewOwner),
		blood.Host("unmatched", hostUnmatched), blood.Host("sells", hostSells), blood.Host("holding", hostHolding),
		blood.Host("save", hostSave), blood.Host("complete", hostComplete))

	storePurchase = blood.Func[report, change](ledger, "store")
	storeGrant    = blood.Func[grant, change](ledger, "grant")
	storeRevoke   = blood.Func[revoke, change](ledger, "revoke")
)

type item struct {
	ID              string `json:"id"`
	OwnerCollection string `json:"owner_collection"`
	Owner           string `json:"owner"`
	Processor       string `json:"processor"`
	Kind            string `json:"kind"`
	ExternalID      string `json:"external_id"`
	Customer        string `json:"customer"`
	Email           string `json:"email"`
	SKU             string `json:"sku"`
	Price           string `json:"price"`
	Quantity        int    `json:"quantity"`
	Status          string `json:"status"`
	RenewsAt        int64  `json:"renews_at"`
	EndsAt          int64  `json:"ends_at"`
	Note            string `json:"note"`
	Updated         int64  `json:"updated"`
}

func itemFrom(r *core.Record) item {
	at := func(field string) int64 { return millis(r.GetDateTime(field).Time()) }
	return item{ID: r.Id, OwnerCollection: r.GetString("owner_collection"), Owner: r.GetString("owner"),
		Processor: r.GetString("processor"), Kind: r.GetString("kind"), ExternalID: r.GetString("external_id"),
		Customer: r.GetString("customer"), Email: r.GetString("email"), SKU: r.GetString("sku"), Price: r.GetString("price"),
		Quantity: r.GetInt("quantity"), Status: r.GetString("status"), RenewsAt: at("renews_at"), EndsAt: at("ends_at"),
		Note: r.GetString("note"), Updated: at("updated")}
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// date is what a date field takes for ms.
func date(ms int64) any {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC()
}

type (
	itemsAt struct {
		Items []item `json:"items"`
		Now   int64  `json:"now"`
	}
	skuGrants struct {
		Key    string         `json:"key"`
		Grants map[string]int `json:"grants"`
	}
	holding struct {
		Items []item      `json:"items"`
		SKUs  []skuGrants `json:"skus"` // the ones those items sell
	}
	holdingAt struct {
		Holding holding `json:"holding"`
		Now     int64   `json:"now"`
	}
	compared struct {
		Item     item     `json:"item"`
		Purchase purchase `json:"purchase"`
		SKU      string   `json:"sku"`
	}
	difference struct {
		Differs bool   `json:"differs"`
		Before  string `json:"before"`
		After   string `json:"after"`
	}
	asked struct {
		SignedIn     bool     `json:"signed_in"`
		PayFirst     bool     `json:"pay_first"`
		Processor    bool     `json:"processor"`
		SKU          bool     `json:"sku"`
		OnSale       bool     `json:"on_sale"`
		AllowOffSale bool     `json:"allow_off_sale"`
		Quantity     int      `json:"quantity"`
		Success      []string `json:"success"` // the first that isn't ""
		Cancel       []string `json:"cancel"`
	}
	terms struct {
		Quantity int    `json:"quantity"`
		Success  string `json:"success"`
		Cancel   string `json:"cancel"`
	}
	itemChange struct {
		Kind             string `json:"kind"`
		Quantity         *int   `json:"quantity"`
		Plan             *bool  `json:"plan"` // whether the new plan's SKU can be subscribed to
		Proration        string `json:"proration"`
		DefaultProration string `json:"default_proration"`
	}
	refunded struct {
		Kind      string `json:"kind"`
		Processor bool   `json:"processor"`
		Amount    int64  `json:"amount"`
	}
	priced struct {
		SKURecurring   bool `json:"sku_recurring"`
		PriceRecurring bool `json:"price_recurring"`
		PriceActive    bool `json:"price_active"`
	}

	report struct {
		Now             int64    `json:"now"`
		Seen            int64    `json:"seen"` // when the item was stored, as of before the purchase was read
		Processor       string   `json:"processor"`
		Purchase        purchase `json:"purchase"`
		SKU             string   `json:"sku"`
		OwnerCollection string   `json:"owner_collection"`
	}
	grant struct {
		OwnerCollection string `json:"owner_collection"`
		Owner           string `json:"owner"`
		SKU             string `json:"sku"`
		Quantity        int    `json:"quantity"`
		EndsAt          int64  `json:"ends_at"`
		Note            string `json:"note"`
	}
	revoke struct {
		Item item  `json:"item"`
		Now  int64 `json:"now"`
	}
	change struct {
		Result    string         `json:"result"`
		Stored    bool           `json:"stored"`
		WasActive bool           `json:"was_active"`
		Changed   bool           `json:"changed"`
		Before    map[string]int `json:"before"`
		After     map[string]int `json:"after"`
		Guest     *guest         `json:"guest"`
	}
	guest struct {
		Checkout string `json:"checkout"`
		Email    string `json:"email"`
		Created  bool   `json:"created"`
	}
)

// --- what the ledger asks of Go ---------------------------------------------------------------------------------

// storing is one store under way: its transaction, and the records its component must not carry.
type storing struct {
	tb     *Billing
	pu     purchase
	rec    *core.Record // the item, once found or saved
	before *billingv1.Item
}

type storingKey struct{}

func under(ctx context.Context) *storing { return ctx.Value(storingKey{}).(*storing) }

// change runs store in a transaction and raises what it changed after the commit, so a handler's error never undoes a
// write. It finishes when the caller goes away: the processor has made the change already.
func (b *Billing) change(ctx context.Context, st *storing, source, eventKind string, store func(context.Context) (change, error)) (written, error) {
	var c change
	err := b.app.RunInTransaction(func(tx core.App) error {
		st.tb = &Billing{app: tx, cfg: b.cfg}
		var err error
		c, err = store(context.WithValue(context.WithoutCancel(ctx), storingKey{}, st))
		return err
	})
	if err != nil || !c.Stored {
		return written{Result: c.Result}, err
	}
	if st.before != nil {
		st.before.Active = c.WasActive
	}
	w := written{Item: st.rec, Result: c.Result}
	if source == sourceReconcile && !c.Changed {
		return w, nil // the daily look at an item that is right
	}
	return w, b.raise(st, c, source, eventKind)
}

type ref struct {
	Processor string `json:"processor"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
}

func hostItem(ctx context.Context, in ref) (*item, error) {
	st := under(ctx)
	rec, err := st.tb.findItem(in.Processor, in.Kind, in.ID)
	if err != nil || rec == nil {
		return nil, err
	}
	st.keep(rec)
	return new(itemFrom(rec)), nil
}

// keep makes rec the item the store changes.
func (st *storing) keep(rec *core.Record) { st.rec, st.before = rec, new(itemOf(rec)) }

type checkout struct {
	ID              string `json:"id"`
	Completed       bool   `json:"completed"`
	OwnerCollection string `json:"owner_collection"`
	Owner           string `json:"owner"`
	Email           string `json:"email"`
}

func hostCheckout(ctx context.Context, id string) (*checkout, error) {
	r, err := under(ctx).tb.app.FindRecordById(CheckoutsCollection, id)
	if errors.Is(err, errNoRows) {
		return nil, nil // the reference is another program's
	}
	if err != nil {
		return nil, err
	}
	return &checkout{ID: r.Id, Completed: r.GetString("status") == "completed", OwnerCollection: r.GetString("owner_collection"),
		Owner: r.GetString("owner"), Email: r.GetString("email")}, nil
}

type owner struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
}

func hostOwner(ctx context.Context, in owner) (*owner, error) {
	r, err := under(ctx).tb.app.FindRecordById(in.Collection, in.ID)
	if errors.Is(err, errNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &owner{r.Collection().Id, r.Id}, nil
}

type buyer struct {
	Collection string `json:"collection"`
	Email      string `json:"email"`
	Checkout   string `json:"checkout"`
}

// hostOwnerByEmail gives the collection as its id, and no owner when none has the address.
func hostOwnerByEmail(ctx context.Context, in buyer) (owner, error) {
	app := under(ctx).tb.app
	col, err := app.FindCollectionByNameOrId(in.Collection)
	if err != nil {
		return owner{}, err
	}
	// processors don't keep an address's case, and not every auth collection's email index ignores it
	rec := &core.Record{}
	err = app.RecordQuery(col).AndWhere(dbx.NewExp("LOWER([[email]]) = LOWER({:e})", dbx.Params{"e": in.Email})).Limit(1).One(rec)
	if errors.Is(err, errNoRows) {
		return owner{Collection: col.Id}, nil
	}
	return owner{col.Id, rec.Id}, err
}

// hostNewOwner asks the app to make an owner; "" when it makes none, and the purchase waits for one.
func hostNewOwner(ctx context.Context, in buyer) (string, error) {
	app := under(ctx).tb.app
	col, err := app.FindCollectionByNameOrId(in.Collection)
	if err != nil {
		return "", err
	}
	oe := &billingv1.OwnerEvent{App: app, Collection: col, Email: in.Email, Checkout: in.Checkout}
	if err := billingv1.OnOwnerNeeded(app).Trigger(oe); err != nil {
		return "", fmt.Errorf("billing: an owner for %s: %w", in.Checkout, err)
	}
	return oe.Owner, nil
}

type unmatched struct {
	SKU             string `json:"sku"`
	OwnerCollection string `json:"owner_collection"`
	Owner           string `json:"owner"`
	Note            string `json:"note"`
}

// hostUnmatched raises OnUnmatched and gives what its handlers decided, the owner's collection as its id.
func hostUnmatched(ctx context.Context, in unmatched) (unmatched, error) {
	st := under(ctx)
	app, pu := st.tb.app, st.pu
	ue := &billingv1.UnmatchedEvent{App: app, Processor: pu.processor, Kind: pu.Kind, ID: pu.ID, Customer: pu.Customer,
		Email: pu.Email, Price: pu.Price, Quantity: pu.Quantity, Metadata: pu.Metadata, Raw: pu.raw,
		SKU: in.SKU, OwnerCollection: in.OwnerCollection, Owner: in.Owner}
	if err := billingv1.OnUnmatched(app).Trigger(ue); err != nil {
		return in, fmt.Errorf("billing: unmatched %s %s: %w", pu.Kind, pu.ID, err)
	}
	out := unmatched{ue.SKU, ue.OwnerCollection, ue.Owner, ue.Note}
	if out.Owner != "" && out.OwnerCollection != "" {
		col, err := app.FindCachedCollectionByNameOrId(out.OwnerCollection)
		if err != nil {
			return in, fmt.Errorf("billing: unmatched %s %s: owner collection: %w", pu.Kind, pu.ID, err)
		}
		out.OwnerCollection = col.Id
	}
	return out, nil
}

func hostSells(ctx context.Context, key string) (bool, error) {
	_, ok := under(ctx).tb.SKUByKey(key)
	return ok, nil
}

func hostHolding(ctx context.Context, in owner) (holding, error) {
	return under(ctx).tb.holding(in.Collection, in.ID)
}

// hostSave writes the item, with the processor's own object, and gives it as stored.
func hostSave(ctx context.Context, in item) (item, error) {
	st := under(ctx)
	if in.ID == "" {
		col, err := st.tb.app.FindCachedCollectionByNameOrId(ItemsCollection)
		if err != nil {
			return in, err
		}
		st.rec = core.NewRecord(col)
	}
	for field, v := range map[string]any{"owner_collection": in.OwnerCollection, "owner": in.Owner, "processor": in.Processor,
		"kind": in.Kind, "external_id": in.ExternalID, "customer": in.Customer, "email": in.Email, "sku": in.SKU,
		"price": in.Price, "quantity": in.Quantity, "status": in.Status, "renews_at": date(in.RenewsAt),
		"ends_at": date(in.EndsAt), "note": in.Note} {
		st.rec.Set(field, v)
	}
	if len(st.pu.raw) > 0 {
		st.rec.Set("data", st.pu.raw)
	}
	if in.ID != "" {
		// may_store tells two stores apart by this, also in one millisecond and when the clock was set back
		at := types.NowDateTime()
		if old := st.rec.GetDateTime("updated"); !at.After(old) {
			at = old.Add(time.Millisecond)
		}
		st.rec.SetRaw("updated", at)
	}
	if err := st.tb.app.Save(st.rec); err != nil {
		return in, err
	}
	return itemFrom(st.rec), nil
}

type completed struct {
	Checkout        string `json:"checkout"`
	Item            string `json:"item"`
	OwnerCollection string `json:"owner_collection"`
	Owner           string `json:"owner"`
}

func hostComplete(ctx context.Context, in completed) (bool, error) {
	app := under(ctx).tb.app
	r, err := app.FindRecordById(CheckoutsCollection, in.Checkout)
	if err != nil {
		return false, err
	}
	r.Set("status", "completed")
	r.Set("item", in.Item)
	r.Set("owner_collection", in.OwnerCollection)
	r.Set("owner", in.Owner)
	return true, app.Save(r)
}

var errChanged = &extkit.Error{Code: "changed", Message: "the item kept changing while its purchase was read", Status: 409}
