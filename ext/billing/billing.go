package billing

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
)

// Billing is billing on one app. Get it with [For].
type Billing struct {
	app core.App
	cfg Config
}

// App returns the app this service belongs to.
func (b *Billing) App() core.App { return b.app }

// --- SKUs ------------------------------------------------------------------------------------------------------

// SKU is a SKU record, read: one thing sold in one configuration. Each processor keeps its own prices for it
// (payments/v1 PriceFor, SKUFor).
type SKU struct {
	ID        string
	Key       string
	Name      string
	Recurring bool
	Grants    map[string]int // entitlement -> amount per unit
	Active    bool
}

func skuOf(r *core.Record) SKU {
	p := SKU{ID: r.Id, Key: r.GetString("key"), Name: r.GetString("name"), Recurring: r.GetString("kind") == billingv1.KindSubscription,
		Active: r.GetBool("active"), Grants: map[string]int{}}
	_ = r.UnmarshalJSONField("grants", &p.Grants)
	return p
}

// SKUs returns every SKU.
func (b *Billing) SKUs() ([]SKU, error) {
	recs, err := b.app.FindRecordsByFilter(SKUsCollection, "", "sort,key", 0, 0)
	if err != nil {
		return nil, err
	}
	out := make([]SKU, 0, len(recs))
	for _, r := range recs {
		out = append(out, skuOf(r))
	}
	return out, nil
}

// SKUByKey returns one SKU.
func (b *Billing) SKUByKey(key string) (SKU, bool) {
	r, err := b.app.FindFirstRecordByData(SKUsCollection, "key", key)
	if err != nil {
		return SKU{}, false
	}
	return skuOf(r), true
}

// skuByPrice finds the SKU a processor's price sells.
func (b *Billing) skuByPrice(ctx context.Context, p paymentsv1.Processor, price string) (SKU, bool, error) {
	ref, err := p.SKUFor(ctx, paymentsv1.PriceRef{Price: price})
	if errors.Is(err, paymentsv1.ErrNotSold) {
		return SKU{}, false, nil
	}
	if err != nil {
		return SKU{}, false, err
	}
	sku, ok := b.SKUByKey(ref.SKU)
	return sku, ok, nil
}

// --- items -----------------------------------------------------------------------------------------------------

func timePtr(d types.DateTime) *time.Time {
	if d.IsZero() {
		return nil
	}
	t := d.Time()
	return &t
}

// itemOf turns an item record into billing/v1's Item, all but whether it's active.
func itemOf(r *core.Record) billingv1.Item {
	return billingv1.Item{
		ID: r.Id, OwnerCollection: r.GetString("owner_collection"), Owner: r.GetString("owner"),
		Processor: r.GetString("processor"), Kind: r.GetString("kind"), ExternalID: r.GetString("external_id"),
		Customer: r.GetString("customer"), SKU: r.GetString("sku"), Quantity: r.GetInt("quantity"),
		Status: r.GetString("status"), RenewsAt: timePtr(r.GetDateTime("renews_at")), EndsAt: timePtr(r.GetDateTime("ends_at")),
		Note: r.GetString("note"), Created: r.GetDateTime("created").Time(), Updated: r.GetDateTime("updated").Time(),
	}
}

// ItemOf turns an item record into billing/v1's Item.
func (b *Billing) ItemOf(r *core.Record) (billingv1.Item, error) {
	out, err := b.itemsOf([]*core.Record{r})
	if err != nil {
		return billingv1.Item{}, err
	}
	return out[0], nil
}

func (b *Billing) itemsOf(recs []*core.Record) ([]billingv1.Item, error) {
	at := itemsAt{Items: make([]item, len(recs)), Now: b.cfg.Now().UnixMilli()}
	for i, r := range recs {
		at.Items[i] = itemFrom(r)
	}
	active, err := activeAt(context.Background(), at)
	if err != nil {
		return nil, err
	}
	out := make([]billingv1.Item, len(recs))
	for i, r := range recs {
		out[i] = itemOf(r)
		out[i].Active = active[i]
	}
	return out, nil
}

func (b *Billing) itemRecords(ownerCollection, owner string) ([]*core.Record, error) {
	return b.app.FindRecordsByFilter(ItemsCollection, "owner_collection = {:c} && owner = {:o}", "-created", 0, 0,
		dbx.Params{"c": ownerCollection, "o": owner})
}

// Items returns an owner's items, newest first.
func (b *Billing) Items(ownerCollection, owner string) ([]billingv1.Item, error) {
	recs, err := b.itemRecords(ownerCollection, owner)
	if err != nil {
		return nil, err
	}
	return b.itemsOf(recs)
}

// holding is an owner's items and the SKUs they are of.
func (b *Billing) holding(ownerCollection, owner string) (holding, error) {
	var out holding
	recs, err := b.itemRecords(ownerCollection, owner)
	if err != nil {
		return out, err
	}
	known := map[string]bool{}
	for _, r := range recs {
		it := itemFrom(r)
		out.Items = append(out.Items, it)
		if known[it.SKU] {
			continue
		}
		known[it.SKU] = true
		if s, ok := b.SKUByKey(it.SKU); ok {
			out.SKUs = append(out.SKUs, skuGrants{s.Key, s.Grants})
		}
	}
	return out, nil
}

// Entitlements sums what an owner's active items grant.
func (b *Billing) Entitlements(ownerCollection, owner string) (billingv1.Entitlements, error) {
	h, err := b.holding(ownerCollection, owner)
	if err != nil {
		return billingv1.Entitlements{}, err
	}
	return tally(context.Background(), holdingAt{h, b.cfg.Now().UnixMilli()})
}

// Entitlement is one entitlement's total for an owner (0 when none).
func (b *Billing) Entitlement(ownerCollection, owner, name string) (int, error) {
	e, err := b.Entitlements(ownerCollection, owner)
	return e.Totals[name], err
}

func (b *Billing) findItem(processor, kind, externalID string) (*core.Record, error) {
	r, err := b.app.FindFirstRecordByFilter(ItemsCollection, "processor = {:p} && kind = {:k} && external_id = {:x}",
		dbx.Params{"p": processor, "k": kind, "x": externalID})
	if errors.Is(err, errNoRows) || r == nil {
		return nil, nil
	}
	return r, err
}

// --- writing what a processor reports ----------------------------------------------------------------------------

// purchase is a subscription or order as a processor reports it, the shape [Billing.write] stores.
type purchase struct {
	Kind      string            `json:"kind"`
	ID        string            `json:"id"`
	Customer  string            `json:"customer"`
	Email     string            `json:"email"`
	Price     string            `json:"price"`
	Quantity  int               `json:"quantity"`
	Status    string            `json:"status"`
	RenewsAt  int64             `json:"renews_at"`
	EndsAt    int64             `json:"ends_at"`
	Reference string            `json:"reference"`
	Metadata  map[string]string `json:"metadata"`

	processor string
	raw       json.RawMessage
}

func millisOf(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return millis(*t)
}

func fromSubscription(s paymentsv1.Subscription) purchase {
	return purchase{Kind: billingv1.KindSubscription, ID: s.ID, Customer: s.Customer, Email: s.Email, Price: s.Price,
		Quantity: s.Quantity, Status: s.Status, RenewsAt: millisOf(s.RenewsAt), EndsAt: millisOf(s.EndsAt), Reference: s.Reference,
		Metadata: s.Metadata, raw: s.Raw}
}

func fromOrder(o paymentsv1.Order) purchase {
	return purchase{Kind: billingv1.KindOrder, ID: o.ID, Customer: o.Customer, Email: o.Email, Price: o.Price,
		Quantity: o.Quantity, Status: o.Status, Reference: o.Reference, Metadata: o.Metadata, raw: o.Raw}
}

const sourceReconcile = "reconcile"

// written is what [Billing.write] did.
type written struct {
	Item   *core.Record // nil: nothing written (Result says why)
	Result string
}

// readPurchase re-reads what ref names from its processor.
func readPurchase(ctx context.Context, p paymentsv1.Processor, ref paymentsv1.Ref) (purchase, error) {
	switch ref.Kind {
	case paymentsv1.KindSubscription:
		s, err := p.Subscription(ctx, ref)
		return fromSubscription(s), err
	case paymentsv1.KindOrder:
		o, err := p.Order(ctx, ref)
		return fromOrder(o), err
	}
	return purchase{}, fmt.Errorf("billing: nothing to read for %s", ref.Kind)
}

// store reads a purchase with read and writes it. When the item was written meanwhile, what was read may be older than
// what the other writer read, so it's read again: webhooks can overlap each other and an owner's own changes, and the
// newest state must win.
func (b *Billing) store(ctx context.Context, p paymentsv1.Processor, ref paymentsv1.Ref, source, eventKind string, read func(again bool) (purchase, error)) (written, error) {
	for try := range 5 {
		seen, err := b.storedAt(p.Name(), ref)
		if err != nil {
			return written{}, err
		}
		pu, err := read(try > 0)
		if err != nil {
			return written{}, err
		}
		w, err := b.write(ctx, p, pu, seen, source, eventKind)
		if !errors.Is(err, errChanged) {
			return w, err
		}
	}
	return written{}, errChanged
}

// storedAt is when the purchase's item was last stored, 0 when it has none.
func (b *Billing) storedAt(processor string, ref paymentsv1.Ref) (int64, error) {
	rec, err := b.findItem(processor, ref.Kind, ref.ID)
	if err != nil || rec == nil {
		return 0, err
	}
	return itemFrom(rec).Updated, nil
}

// write stores a purchase read when its item was as of seen: as the item it has, or a new one for the owner its checkout
// names. errChanged when the item was written since.
func (b *Billing) write(ctx context.Context, p paymentsv1.Processor, pu purchase, seen int64, source, eventKind string) (written, error) {
	// which SKU the price sells, asked before the transaction: the processor reads its own table
	sku, _, err := b.skuByPrice(ctx, p, pu.Price)
	if err != nil {
		return written{}, err
	}
	settings, err := b.Settings()
	if err != nil {
		return written{}, err
	}
	pu.processor = p.Name()
	return b.change(ctx, &storing{pu: pu}, source, eventKind, func(ctx context.Context) (change, error) {
		return storePurchase(ctx, report{Now: b.cfg.Now().UnixMilli(), Seen: seen, Processor: pu.processor, Purchase: pu,
			SKU: sku.Key, OwnerCollection: settings.OwnerCollection})
	})
}

// raise fires the item and guest hooks after a write committed. One's error doesn't stop the other: when the processor
// sends the event again, the item is there already and its guest event wouldn't come back.
func (b *Billing) raise(st *storing, c change, source, eventKind string) error {
	after, err := b.ItemOf(st.rec)
	if err != nil {
		return err
	}
	err = billingv1.OnItemChanged(b.app).Trigger(&billingv1.ItemEvent{App: b.app, Before: st.before, After: after,
		EntitlementsBefore: c.Before, EntitlementsAfter: c.After, Source: source, EventKind: eventKind})
	if c.Guest == nil {
		return err
	}
	return errors.Join(err, billingv1.OnGuestPurchase(b.app).Trigger(&billingv1.GuestEvent{App: b.app, Item: after,
		Checkout: c.Guest.Checkout, Email: c.Guest.Email, Created: c.Guest.Created}))
}

// --- webhooks ----------------------------------------------------------------------------------------------------

// Apply handles a processor's events: re-read what each is about and write it. It logs every event.
func (b *Billing) Apply(ctx context.Context, p paymentsv1.Processor, events []paymentsv1.Event) (int, error) {
	applied := 0
	var errs []error
	for _, ev := range events {
		res, itemID, err := b.applyOne(ctx, p, ev)
		if err != nil {
			errs = append(errs, err)
		} else if itemID != "" {
			applied++
		}
		b.logEvent(p.Name(), ev, itemID, res, err)
	}
	return applied, errors.Join(errs...)
}

func (b *Billing) applyOne(ctx context.Context, p paymentsv1.Processor, ev paymentsv1.Event) (string, string, error) {
	switch ev.About.Kind {
	case paymentsv1.KindSubscription, paymentsv1.KindOrder:
	default:
		return "ignored: about " + ev.About.Kind, "", nil
	}
	w, err := b.store(ctx, p, ev.About, "webhook", ev.Kind, func(bool) (purchase, error) {
		pu, err := readPurchase(ctx, p, ev.About)
		pu.Reference = cmp.Or(pu.Reference, ev.Reference)
		pu.Email = cmp.Or(pu.Email, ev.Email)
		return pu, err
	})
	if err != nil {
		return "", "", err
	}
	if w.Item == nil {
		return w.Result, "", nil
	}
	return w.Result, w.Item.Id, nil
}

func (b *Billing) logEvent(processor string, ev paymentsv1.Event, item, result string, err error) {
	col, cerr := b.app.FindCachedCollectionByNameOrId(EventsCollection)
	if cerr != nil {
		return
	}
	r := core.NewRecord(col)
	r.Set("processor", processor)
	r.Set("event_id", ev.ID)
	r.Set("type", ev.Type)
	r.Set("kind", ev.Kind)
	r.Set("about", ev.About.Kind+":"+ev.About.ID)
	r.Set("item", item)
	r.Set("result", result)
	if err != nil {
		r.Set("error", err.Error())
	}
	if serr := b.app.Save(r); serr != nil {
		b.app.Logger().Warn("billing: log event", "error", serr)
	}
}

// --- sync and reconcile ------------------------------------------------------------------------------------------

// Sync re-reads one item from its processor and writes what it finds.
func (b *Billing) Sync(ctx context.Context, itemID string, source string) (*core.Record, error) {
	rec, err := b.app.FindRecordById(ItemsCollection, itemID)
	if err != nil {
		return nil, errNoItem
	}
	if rec.GetString("kind") == billingv1.KindManual {
		return rec, nil
	}
	p, ok := paymentsv1.Contract.Get(b.app, rec.GetString("processor"))
	if !ok {
		return nil, fmt.Errorf("billing: processor %q isn't installed", rec.GetString("processor"))
	}
	ref := paymentsv1.Ref{Kind: rec.GetString("kind"), ID: rec.GetString("external_id")}
	w, err := b.store(ctx, p, ref, source, "", func(bool) (purchase, error) { return readPurchase(ctx, p, ref) })
	if err != nil {
		return nil, err
	}
	return w.Item, nil
}

// Reconcile re-reads every item that hasn't ended and corrects those that differ; with dryRun it only reports them.
func (b *Billing) Reconcile(dryRun bool) (billingv1.ReconcileResult, error) {
	res := billingv1.ReconcileResult{Changed: []billingv1.ItemChange{}}
	recs, err := b.app.FindRecordsByFilter(ItemsCollection,
		"kind != 'manual' && status != {:ended} && status != {:refunded}", "created", 0, 0,
		dbx.Params{"ended": paymentsv1.Ended, "refunded": paymentsv1.Refunded})
	if err != nil {
		return res, err
	}
	for _, rec := range recs {
		res.Checked++
		c, err := b.reconcile(context.Background(), rec.Id, dryRun)
		if c != nil {
			res.Changed = append(res.Changed, *c)
		}
		if err != nil {
			res.Errors = append(res.Errors, billingv1.ReconcileErr{Item: rec.Id, Error: err.Error()})
		}
	}
	return res, nil
}

// reconcile corrects one item. It gives what differed, nil for nothing. An item that is right is stored again too: a
// webhook's handler that read an older purchase then reads it again, instead of storing it after this.
func (b *Billing) reconcile(ctx context.Context, id string, dryRun bool) (*billingv1.ItemChange, error) {
	for range 5 {
		rec, err := b.app.FindRecordById(ItemsCollection, id)
		if err != nil {
			return nil, err
		}
		p, ok := paymentsv1.Contract.Get(b.app, rec.GetString("processor"))
		if !ok {
			return nil, errors.New("processor " + rec.GetString("processor") + " isn't installed")
		}
		pu, err := readPurchase(ctx, p, paymentsv1.Ref{Kind: rec.GetString("kind"), ID: rec.GetString("external_id")})
		if err != nil {
			return nil, err
		}
		sku, _, err := b.skuByPrice(ctx, p, pu.Price)
		if err != nil {
			return nil, err
		}
		it := itemFrom(rec)
		d, err := compare(ctx, compared{it, pu, sku.Key})
		if err != nil {
			return nil, err
		}
		var c *billingv1.ItemChange
		if d.Differs {
			c = &billingv1.ItemChange{Item: id, Before: d.Before, After: d.After}
		}
		if dryRun {
			return c, nil
		}
		if _, err := b.write(ctx, p, pu, it.Updated, sourceReconcile, ""); !errors.Is(err, errChanged) {
			return c, err
		}
	}
	return nil, errChanged
}

// --- manual grants -------------------------------------------------------------------------------------------------

// Grant gives an owner a manual item.
func (b *Billing) Grant(in billingv1.GrantInput) (*core.Record, error) {
	s, err := b.Settings()
	if err != nil {
		return nil, err
	}
	collName := in.OwnerCollection
	if collName == "" {
		collName = s.OwnerCollection
	}
	col, err := b.app.FindCollectionByNameOrId(collName)
	if err != nil || !col.IsAuth() {
		return nil, badRequest("no auth collection named " + collName)
	}
	if _, err := b.app.FindRecordById(col, in.Owner); err != nil {
		return nil, badRequest("no owner " + in.Owner + " in " + col.Name)
	}
	w, err := b.change(context.Background(), &storing{}, "grant", "", func(ctx context.Context) (change, error) {
		return storeGrant(ctx, grant{OwnerCollection: col.Id, Owner: in.Owner, SKU: in.SKU, Quantity: in.Quantity,
			EndsAt: millisOf(in.EndsAt), Note: in.Note})
	})
	return w.Item, err
}

// Revoke ends a manual item.
func (b *Billing) Revoke(itemID string) (*core.Record, error) {
	st := &storing{}
	w, err := b.change(context.Background(), st, "grant", "", func(ctx context.Context) (change, error) {
		rec, err := st.tb.app.FindRecordById(ItemsCollection, itemID)
		if err != nil {
			return change{}, errNoItem
		}
		st.keep(rec)
		return storeRevoke(ctx, revoke{itemFrom(rec), b.cfg.Now().UnixMilli()})
	})
	return w.Item, err
}
