package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"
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

// active reports whether an item counts toward entitlements at now.
func active(kind, status string, endsAt time.Time, now time.Time) bool {
	switch kind {
	case billingv1.KindSubscription:
		switch status {
		case paymentsv1.Trialing, paymentsv1.Active, paymentsv1.PastDue:
			return true
		case paymentsv1.Cancelling:
			return endsAt.IsZero() || now.Before(endsAt)
		}
		return false
	case billingv1.KindOrder:
		return status == paymentsv1.Paid || status == paymentsv1.PartiallyRefunded
	case billingv1.KindManual:
		return status == paymentsv1.Active && (endsAt.IsZero() || now.Before(endsAt))
	}
	return false
}

func timePtr(d types.DateTime) *time.Time {
	if d.IsZero() {
		return nil
	}
	t := d.Time()
	return &t
}

// ItemOf turns an item record into billing/v1's Item.
func (b *Billing) ItemOf(r *core.Record) billingv1.Item { return itemAt(r, b.cfg.Now()) }

// itemAt is ItemOf with Active as of now.
func itemAt(r *core.Record, now time.Time) billingv1.Item {
	return billingv1.Item{
		ID: r.Id, OwnerCollection: r.GetString("owner_collection"), Owner: r.GetString("owner"),
		Processor: r.GetString("processor"), Kind: r.GetString("kind"), ExternalID: r.GetString("external_id"),
		Customer: r.GetString("customer"), SKU: r.GetString("sku"), Quantity: r.GetInt("quantity"),
		Status: r.GetString("status"), RenewsAt: timePtr(r.GetDateTime("renews_at")), EndsAt: timePtr(r.GetDateTime("ends_at")),
		Note: r.GetString("note"), Created: r.GetDateTime("created").Time(), Updated: r.GetDateTime("updated").Time(),
		Active: active(r.GetString("kind"), r.GetString("status"), r.GetDateTime("ends_at").Time(), now),
	}
}

// Items returns an owner's items, newest first.
func (b *Billing) Items(ownerCollection, owner string) ([]billingv1.Item, error) {
	recs, err := b.itemRecords(ownerCollection, owner)
	if err != nil {
		return nil, err
	}
	out := make([]billingv1.Item, 0, len(recs))
	for _, r := range recs {
		out = append(out, b.ItemOf(r))
	}
	return out, nil
}

func (b *Billing) itemRecords(ownerCollection, owner string) ([]*core.Record, error) {
	return b.app.FindRecordsByFilter(ItemsCollection, "owner_collection = {:c} && owner = {:o}", "-created", 0, 0,
		dbx.Params{"c": ownerCollection, "o": owner})
}

// Entitlements sums what an owner's active items grant.
func (b *Billing) Entitlements(ownerCollection, owner string) (billingv1.Entitlements, error) {
	items, err := b.Items(ownerCollection, owner)
	if err != nil {
		return billingv1.Entitlements{Totals: map[string]int{}, Sources: []billingv1.EntitlementPart{}}, err
	}
	return b.tally(items), nil
}

// tally sums what the active ones of items grant.
func (b *Billing) tally(items []billingv1.Item) billingv1.Entitlements {
	out := billingv1.Entitlements{Totals: map[string]int{}, Sources: []billingv1.EntitlementPart{}}
	skus := map[string]SKU{}
	for _, it := range items {
		if !it.Active {
			continue
		}
		p, ok := skus[it.SKU]
		if !ok {
			p, _ = b.SKUByKey(it.SKU)
			skus[it.SKU] = p
		}
		q := max(it.Quantity, 1)
		for name, per := range p.Grants {
			n := per * q
			out.Totals[name] += n
			out.Sources = append(out.Sources, billingv1.EntitlementPart{Name: name, Amount: n, Item: it.ID})
		}
	}
	return out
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
	Kind      string
	ID        string
	Customer  string
	Email     string
	Price     string
	Quantity  int
	Status    string
	RenewsAt  *time.Time
	EndsAt    *time.Time
	Reference string
	Metadata  map[string]string
	Raw       json.RawMessage
}

func fromSubscription(s paymentsv1.Subscription) purchase {
	return purchase{Kind: billingv1.KindSubscription, ID: s.ID, Customer: s.Customer, Email: s.Email, Price: s.Price,
		Quantity: s.Quantity, Status: s.Status, RenewsAt: s.RenewsAt, EndsAt: s.EndsAt, Reference: s.Reference,
		Metadata: s.Metadata, Raw: s.Raw}
}

func fromOrder(o paymentsv1.Order) purchase {
	return purchase{Kind: billingv1.KindOrder, ID: o.ID, Customer: o.Customer, Email: o.Email, Price: o.Price,
		Quantity: o.Quantity, Status: o.Status, Reference: o.Reference, Metadata: o.Metadata, Raw: o.Raw}
}

// written is what [Billing.write] did.
type written struct {
	Item   *core.Record // nil: nothing written (Result says why)
	Result string
	Guest  *billingv1.GuestEvent // a pay-first purchase found or created its owner
	Event  *billingv1.ItemEvent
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

// errChanged: the item was stored again after its purchase was read, so the purchase may be older than the item.
var errChanged = &extkit.Error{Code: "changed", Message: "the item kept changing while it was read from its processor; try again", Status: http.StatusConflict}

// stamp identifies what an item holds ("" for no item), to tell whether it was stored since.
func stamp(r *core.Record) string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	for _, f := range []string{"updated", "owner_collection", "owner", "sku", "price", "customer", "email", "quantity", "status", "renews_at", "ends_at"} {
		fmt.Fprintf(&b, "%q ", r.GetString(f))
	}
	return b.String()
}

// touch dates a stored item later than it was, also in one millisecond and when the clock was set back, so that every
// store changes its stamp.
func touch(rec *core.Record) {
	if rec.IsNew() {
		return
	}
	at := types.NowDateTime()
	if old := rec.GetDateTime("updated"); !at.After(old) {
		at = old.Add(time.Millisecond)
	}
	rec.SetRaw("updated", at)
}

// confirm stores an item again as it is, after its purchase was read and matched it: a webhook that read the purchase
// earlier then reads it again, rather than store an older state. errChanged when the item was stored since seen.
func (b *Billing) confirm(seen *core.Record) error {
	return b.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById(ItemsCollection, seen.Id)
		if err != nil {
			return err
		}
		if stamp(rec) != stamp(seen) {
			return errChanged
		}
		touch(rec)
		return tx.Save(rec)
	})
}

// write reads the purchase ref names and stores it as an item. When the item was stored by someone else after the
// read began, what was read may be the older state, so it reads again. act, when set, makes a change at the processor
// and returns the purchase after it, in place of the first read. fill, when set, completes what was read.
func (b *Billing) write(ctx context.Context, p paymentsv1.Processor, ref paymentsv1.Ref, source, eventKind string, fill func(*purchase), act func() (purchase, error)) (written, error) {
	for range 5 {
		rec, err := b.findItem(p.Name(), ref.Kind, ref.ID)
		if err != nil {
			return written{}, err
		}
		var pu purchase
		if act != nil {
			pu, err = act()
			act = nil // it's changed there now; from here on only read
		} else {
			pu, err = readPurchase(ctx, p, ref)
		}
		if err != nil {
			return written{}, err
		}
		if fill != nil {
			fill(&pu)
		}
		w, err := b.store(ctx, p, pu, stamp(rec), source, eventKind)
		if !errors.Is(err, errChanged) {
			return w, err
		}
	}
	return written{}, errChanged
}

// store stores a purchase that was read when its item was as of seen: as the item it has, or a new one for the owner
// its checkout names. Hooks run after the transaction commits, so a handler's error never undoes the write.
func (b *Billing) store(ctx context.Context, p paymentsv1.Processor, pu purchase, seen, source, eventKind string) (written, error) {
	processor := p.Name()
	// which SKU the price sells, asked before the transaction: the processor reads its own table
	sku, ok, err := b.skuByPrice(ctx, p, pu.Price)
	if err != nil {
		return written{}, err
	}
	settings, err := b.Settings()
	if err != nil {
		return written{}, err
	}
	var w written
	err = b.app.RunInTransaction(func(tx core.App) error {
		tb := &Billing{app: tx, cfg: b.cfg}
		rec, err := tb.findItem(processor, pu.Kind, pu.ID)
		if err != nil {
			return err
		}
		if stamp(rec) != seen {
			return errChanged
		}
		var checkout *core.Record
		if pu.Reference != "" {
			checkout, _ = tx.FindRecordById(CheckoutsCollection, pu.Reference)
		}
		if rec == nil {
			var ownerColl, owner, note string
			var guest *billingv1.GuestEvent
			if ok {
				if ownerColl, owner, guest, err = tb.ownerFor(settings, checkout, pu); err != nil {
					return err
				}
			}
			if !ok || owner == "" {
				// a purchase Billing can't place on its own: the app may know whose it is (OnUnmatched)
				if sku, ok, ownerColl, owner, note, err = tb.unmatched(processor, pu, sku, ok, ownerColl, owner); err != nil {
					return err
				}
			}
			if !ok {
				w.Result = "no SKU sells price " + pu.Price
				return nil
			}
			if owner == "" {
				w.Result = "not tied to an owner yet"
				return nil
			}
			col, err := tx.FindCachedCollectionByNameOrId(ItemsCollection)
			if err != nil {
				return err
			}
			rec = core.NewRecord(col)
			rec.Set("owner_collection", ownerColl)
			rec.Set("owner", owner)
			rec.Set("processor", processor)
			rec.Set("kind", pu.Kind)
			rec.Set("external_id", pu.ID)
			if note != "" {
				rec.Set("note", note)
			}
			w.Guest = guest
		}
		if ok {
			rec.Set("sku", sku.Key)
		}
		rec.Set("price", pu.Price)
		rec.Set("customer", pu.Customer)
		if pu.Email != "" {
			rec.Set("email", pu.Email)
		}
		rec.Set("quantity", max(pu.Quantity, 1))
		rec.Set("status", pu.Status)
		rec.Set("renews_at", timeOrEmpty(pu.RenewsAt))
		rec.Set("ends_at", timeOrEmpty(pu.EndsAt))
		if len(pu.Raw) > 0 {
			rec.Set("data", pu.Raw)
		}
		if w.Event, err = tb.save(rec, source, eventKind); err != nil {
			return err
		}
		if checkout != nil && checkout.GetString("status") != "completed" {
			checkout.Set("status", "completed")
			checkout.Set("item", rec.Id)
			if checkout.GetString("owner") == "" {
				checkout.Set("owner_collection", rec.GetString("owner_collection"))
				checkout.Set("owner", rec.GetString("owner"))
			}
			if err := tx.Save(checkout); err != nil {
				return err
			}
		}
		w.Item = rec
		w.Result = fmt.Sprintf("%s %s ×%d", pu.Kind, pu.Status, rec.GetInt("quantity"))
		return nil
	})
	if err != nil || w.Item == nil {
		return w, err
	}
	return w, b.raise(&w)
}

// save stores an item inside b's transaction and returns the change to raise once it commits. The totals before count
// the item as it was when it was last stored: a paid period that has run out since is a loss this change reports. The
// changes an app is told of then add up to what the owner has.
func (b *Billing) save(rec *core.Record, source, eventKind string) (*billingv1.ItemEvent, error) {
	ev := &billingv1.ItemEvent{Source: source, EventKind: eventKind}
	if !rec.IsNew() {
		old := rec.Original()
		it := itemAt(old, old.GetDateTime("updated").Time())
		ev.Before = &it
	}
	coll, owner := rec.GetString("owner_collection"), rec.GetString("owner")
	had, err := b.itemRecords(coll, owner)
	if err != nil {
		return nil, err
	}
	touch(rec)
	if err := b.app.Save(rec); err != nil {
		return nil, err
	}
	has, err := b.itemRecords(coll, owner)
	if err != nil {
		return nil, err
	}
	now := rec.GetDateTime("updated").Time()
	totals := func(recs []*core.Record, own *billingv1.Item) map[string]int {
		items := make([]billingv1.Item, 0, len(recs))
		for _, r := range recs {
			if own != nil && r.Id == own.ID {
				items = append(items, *own)
			} else {
				items = append(items, itemAt(r, now))
			}
		}
		return b.tally(items).Totals
	}
	ev.After = itemAt(rec, now)
	ev.EntitlementsBefore, ev.EntitlementsAfter = totals(had, ev.Before), totals(has, nil)
	return ev, nil
}

// raise fires the item and guest hooks after a write committed. The guest hook runs even when an item handler fails:
// the processor sends the event again, but by then the item is stored and nobody is a guest.
func (b *Billing) raise(w *written) error {
	w.Event.App = b.app
	err := billingv1.OnItemChanged(b.app).Trigger(w.Event)
	if w.Guest == nil {
		return err
	}
	w.Guest.App = b.app
	w.Guest.Item = w.Event.After
	return errors.Join(err, billingv1.OnGuestPurchase(b.app).Trigger(w.Guest))
}

func timeOrEmpty(t *time.Time) any {
	if t == nil || t.IsZero() {
		return ""
	}
	return *t
}

// unmatched raises OnUnmatched for a new purchase with no SKU or no owner and returns what its handlers decided: the SKU
// (the price's own, or the one a handler named), the owner and the note to store. The owner's collection comes back as
// its id.
func (b *Billing) unmatched(processor string, pu purchase, sku SKU, ok bool, ownerColl, owner string) (SKU, bool, string, string, string, error) {
	ue := &billingv1.UnmatchedEvent{App: b.app, Processor: processor, Kind: pu.Kind, ID: pu.ID, Customer: pu.Customer,
		Email: pu.Email, Price: pu.Price, Quantity: pu.Quantity, Metadata: pu.Metadata, Raw: pu.Raw,
		OwnerCollection: ownerColl, Owner: owner}
	if ok {
		ue.SKU = sku.Key
	}
	if err := billingv1.OnUnmatched(b.app).Trigger(ue); err != nil {
		return sku, ok, ownerColl, owner, "", fmt.Errorf("billing: unmatched %s %s: %w", pu.Kind, pu.ID, err)
	}
	if !ok && ue.SKU != "" {
		sku, ok = b.SKUByKey(ue.SKU)
	}
	if ue.Owner == "" || ue.OwnerCollection == "" {
		return sku, ok, ownerColl, owner, ue.Note, nil
	}
	col, err := b.app.FindCachedCollectionByNameOrId(ue.OwnerCollection)
	if err != nil {
		return sku, ok, ownerColl, owner, "", fmt.Errorf("billing: unmatched %s %s: owner collection: %w", pu.Kind, pu.ID, err)
	}
	return sku, ok, col.Id, ue.Owner, ue.Note, nil
}

// ownerFor decides who a new item belongs to: its checkout's owner; for a pay-first checkout, the owner with the
// checkout email (created when the settings allow). "" means not yet.
func (b *Billing) ownerFor(s Settings, checkout *core.Record, pu purchase) (coll, owner string, guest *billingv1.GuestEvent, err error) {
	if checkout != nil && checkout.GetString("owner") != "" {
		return checkout.GetString("owner_collection"), checkout.GetString("owner"), nil, nil
	}
	if checkout == nil {
		// a purchase made outside billing's checkout (the processor's own link) names its owner in metadata
		if pu.Metadata["owner"] != "" && pu.Metadata["owner_collection"] != "" {
			if r, err := b.app.FindRecordById(pu.Metadata["owner_collection"], pu.Metadata["owner"]); err == nil {
				return r.Collection().Id, r.Id, nil, nil
			}
		}
		return "", "", nil, nil
	}
	coll = checkout.GetString("owner_collection")
	if coll == "" {
		coll = s.OwnerCollection
	}
	col, err := b.app.FindCollectionByNameOrId(coll)
	if err != nil {
		return "", "", nil, err
	}
	email := strings.TrimSpace(pu.Email)
	if email == "" {
		email = strings.TrimSpace(checkout.GetString("email"))
	}
	if email == "" {
		return "", "", nil, nil
	}
	guest = &billingv1.GuestEvent{Checkout: checkout.Id, Email: email}
	// processors don't keep an address's case, and not every auth collection's email index ignores it
	rec := &core.Record{}
	err = b.app.RecordQuery(col).AndWhere(dbx.NewExp("LOWER([[email]]) = LOWER({:e})", dbx.Params{"e": email})).Limit(1).One(rec)
	if err == nil {
		return col.Id, rec.Id, guest, nil
	}
	if !errors.Is(err, errNoRows) {
		return "", "", nil, err
	}
	// no owner has this email: the app makes one, or the purchase waits for one
	oe := &billingv1.OwnerEvent{App: b.app, Collection: col, Email: email, Checkout: checkout.Id}
	if err := billingv1.OnOwnerNeeded(b.app).Trigger(oe); err != nil {
		return "", "", nil, fmt.Errorf("billing: an owner for %s: %w", checkout.Id, err)
	}
	if oe.Owner == "" {
		return "", "", nil, nil
	}
	guest.Created = true
	return col.Id, oe.Owner, guest, nil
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
	w, err := b.write(ctx, p, ev.About, "webhook", ev.Kind, func(pu *purchase) {
		if pu.Reference == "" {
			pu.Reference = ev.Reference
		}
		if pu.Email == "" {
			pu.Email = ev.Email
		}
	}, nil)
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
	w, err := b.write(ctx, p, refOf(rec), source, "", nil, nil)
	if err != nil {
		return nil, err
	}
	return w.Item, nil
}

// refOf names an item's purchase at its processor.
func refOf(item *core.Record) paymentsv1.Ref {
	return paymentsv1.Ref{Kind: item.GetString("kind"), ID: item.GetString("external_id")}
}

// compare says how an item differs from its purchase, as it is and as it would be: the status and quantity, then
// whatever else differs. sku is what the purchase's price sells, "" when nothing does (the item then keeps its own).
func compare(item *core.Record, pu purchase, sku string) (was, now string, differs bool) {
	was = fmt.Sprintf("%s ×%d", item.GetString("status"), item.GetInt("quantity"))
	now = fmt.Sprintf("%s ×%d", pu.Status, max(pu.Quantity, 1))
	differs = was != now
	add := func(before, after string) {
		if before != after {
			was, now, differs = was+", "+before, now+", "+after, true
		}
	}
	if sku == "" {
		sku = item.GetString("sku")
	}
	add(item.GetString("sku")+" at "+item.GetString("price"), sku+" at "+pu.Price)
	date := func(t *time.Time) string {
		if t == nil || t.IsZero() {
			return "never"
		}
		return t.UTC().Truncate(time.Millisecond).Format(time.RFC3339Nano) // as PocketBase stores it
	}
	add("renews "+date(timePtr(item.GetDateTime("renews_at"))), "renews "+date(pu.RenewsAt))
	add("ends "+date(timePtr(item.GetDateTime("ends_at"))), "ends "+date(pu.EndsAt))
	add("customer "+item.GetString("customer"), "customer "+pu.Customer)
	if pu.Email != "" {
		add(item.GetString("email"), pu.Email)
	}
	return was, now, differs
}

// Reconcile re-reads every item that hasn't ended; with dryRun it only reports what would change.
func (b *Billing) Reconcile(dryRun bool) (billingv1.ReconcileResult, error) {
	res := billingv1.ReconcileResult{Changed: []billingv1.ItemChange{}}
	recs, err := b.app.FindRecordsByFilter(ItemsCollection,
		"kind != 'manual' && status != {:ended} && status != {:refunded}", "created", 0, 0,
		dbx.Params{"ended": paymentsv1.Ended, "refunded": paymentsv1.Refunded})
	if err != nil {
		return res, err
	}
	ctx := context.Background()
	for _, rec := range recs {
		res.Checked++
		p, ok := paymentsv1.Contract.Get(b.app, rec.GetString("processor"))
		if !ok {
			res.Errors = append(res.Errors, billingv1.ReconcileErr{Item: rec.Id, Error: "processor " + rec.GetString("processor") + " isn't installed"})
			continue
		}
		pu, err := readPurchase(ctx, p, refOf(rec))
		var sku SKU
		if err == nil {
			sku, _, err = b.skuByPrice(ctx, p, pu.Price)
		}
		if err != nil {
			res.Errors = append(res.Errors, billingv1.ReconcileErr{Item: rec.Id, Error: err.Error()})
			continue
		}
		was, now, differs := compare(rec, pu, sku.Key)
		if differs {
			res.Changed = append(res.Changed, billingv1.ItemChange{Item: rec.Id, Before: was, After: now})
		}
		if dryRun {
			continue
		}
		if !differs {
			err := b.confirm(rec)
			if err == nil {
				continue
			}
			if !errors.Is(err, errChanged) {
				res.Errors = append(res.Errors, billingv1.ReconcileErr{Item: rec.Id, Error: err.Error()})
				continue
			}
		}
		if _, err := b.write(ctx, p, refOf(rec), "reconcile", "", nil, nil); err != nil {
			res.Errors = append(res.Errors, billingv1.ReconcileErr{Item: rec.Id, Error: err.Error()})
		}
	}
	return res, nil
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
	if _, ok := b.SKUByKey(in.SKU); !ok {
		return nil, billingv1.ErrUnknownSKU
	}
	items, err := b.app.FindCachedCollectionByNameOrId(ItemsCollection)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(items)
	rec.Set("owner_collection", col.Id)
	rec.Set("owner", in.Owner)
	rec.Set("kind", billingv1.KindManual)
	rec.Set("sku", in.SKU)
	rec.Set("quantity", max(in.Quantity, 1))
	rec.Set("status", paymentsv1.Active)
	rec.Set("ends_at", timeOrEmpty(in.EndsAt))
	rec.Set("note", in.Note)
	w := written{Item: rec}
	err = b.app.RunInTransaction(func(tx core.App) error {
		w.Event, err = (&Billing{app: tx, cfg: b.cfg}).save(rec, "grant", "")
		return err
	})
	if err != nil {
		return nil, err
	}
	return rec, b.raise(&w)
}

// Revoke ends a manual item.
func (b *Billing) Revoke(itemID string) (*core.Record, error) {
	var w written
	err := b.app.RunInTransaction(func(tx core.App) error {
		rec, err := tx.FindRecordById(ItemsCollection, itemID)
		if err != nil {
			return errNoItem
		}
		if rec.GetString("kind") != billingv1.KindManual {
			return badRequest("only manual items can be revoked; cancel or refund the others")
		}
		rec.Set("status", paymentsv1.Ended)
		rec.Set("ends_at", b.cfg.Now())
		w.Item = rec
		w.Event, err = (&Billing{app: tx, cfg: b.cfg}).save(rec, "grant", "")
		return err
	})
	if err != nil {
		return nil, err
	}
	return w.Item, b.raise(&w)
}
