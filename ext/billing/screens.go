package billing

import (
	"embed"
	"errors"
	"io/fs"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"
)

// The extension's unpublished API, at /api/_ext/billing/: what its screens in both dashboards (ui/
// and superdash/) need beyond billing/v1 and the records API. It changes with the screens, with no promise to anyone else.

//go:embed ui
var uiFiles embed.FS

// UI is Billing's screens in PocketBase's dashboard (main.js).
func UI() fs.FS {
	sub, _ := fs.Sub(uiFiles, "ui")
	return sub
}

// refundable is what a refund in full gives back, for the question before it.
type refundable struct {
	paymentsv1.Money
	// Paid is true for the amount the processor says was paid (an order). For a subscription it's false: the amount is
	// its price now times its quantity, and the latest payment may differ (tax, discounts, a change mid-period).
	Paid bool `json:"paid"`
}

func (b *Billing) bindScreens(se *core.ServeEvent) {
	se.UIExtensions = append(se.UIExtensions, core.UIExtension{Name: Name, FS: UI()})
	g := extkit.ExtRoutes(se, Name)
	// Set the price new checkouts of a SKU use at a processor. The SKU's older prices stay for renewals.
	g.POST("/price", extkit.ExtJSON(func(e *core.RequestEvent) (any, error) {
		var in struct {
			Processor string `json:"processor"`
			SKU       string `json:"sku"`
			Price     string `json:"price"`
		}
		if err := e.BindBody(&in); err != nil {
			return nil, badRequest("invalid price")
		}
		in.Price = strings.TrimSpace(in.Price)
		p, ok := paymentsv1.Contract.Get(b.app, in.Processor)
		if !ok {
			return nil, badRequest("no payment processor named " + in.Processor + " is installed")
		}
		if in.Price == "" {
			return nil, badRequest("enter the price's id")
		}
		if _, ok := b.SKUByKey(in.SKU); !ok {
			return nil, billingv1.ErrUnknownSKU
		}
		ctx := e.Request.Context()
		has, err := p.SKUFor(ctx, paymentsv1.PriceRef{Price: in.Price})
		if err != nil && !errors.Is(err, paymentsv1.ErrNotSold) {
			return nil, asError(err)
		}
		if err == nil && has.SKU != in.SKU {
			return nil, badRequest("This is a price of " + has.SKU + " already.")
		}
		out, err := p.SetSKU(ctx, paymentsv1.SKUPrice{SKU: in.SKU, Price: in.Price, Sells: true})
		return out, asError(err)
	}))
	g.GET("/refundable", extkit.ExtJSON(func(e *core.RequestEvent) (any, error) {
		rec, err := b.app.FindRecordById(ItemsCollection, e.Request.URL.Query().Get("item"))
		if err != nil {
			return nil, errNoItem
		}
		p, ok := paymentsv1.Contract.Get(b.app, rec.GetString("processor"))
		if !ok {
			return nil, badRequest("that item has no processor to refund through")
		}
		ctx := e.Request.Context()
		if rec.GetString("kind") == paymentsv1.KindOrder {
			o, err := p.Order(ctx, paymentsv1.Ref{Kind: paymentsv1.KindOrder, ID: rec.GetString("external_id")})
			return refundable{Money: o.Amount, Paid: true}, asError(err)
		}
		pr, err := p.Price(ctx, paymentsv1.PriceRef{Price: rec.GetString("price")})
		pr.Amount.Amount *= int64(max(rec.GetInt("quantity"), 1))
		return refundable{Money: pr.Amount}, asError(err)
	}))
}
