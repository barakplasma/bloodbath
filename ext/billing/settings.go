package billing

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	kvv1 "pocketone.dev/ext/contracts/kv/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	settingsv1 "pocketone.dev/ext/contracts/settings/v1"
	"pocketone.dev/ext/extkit"
)

// settingsName is where the settings live in the app's key-value store (kv/v1).
const settingsName = "_billing/settings"

// Settings are billing's own settings, edited on the Billing page.
type Settings struct {
	// CheckoutProcessor takes new checkouts (a payments/v1 key). Empty: the only installed processor.
	CheckoutProcessor string `json:"checkoutProcessor"`
	// OwnerCollection is the auth collection that buys (default users).
	OwnerCollection string `json:"ownerCollection"`
	// PayFirst lets signed-out visitors check out; the purchase is tied to an owner by its checkout email.
	PayFirst bool `json:"payFirst"`
	// SuccessURL and CancelURL are where the processor sends buyers back (default: the Application URL).
	SuccessURL string `json:"successUrl"`
	CancelURL  string `json:"cancelUrl"`
	// Proration is how quantity and plan changes are billed when the caller doesn't say: now, next_period or none.
	Proration string `json:"proration"`
	// Reconcile re-reads every item that hasn't ended from its processor once a day.
	Reconcile bool `json:"reconcile"`
}

func (s *Settings) defaults() {
	if s.OwnerCollection == "" {
		s.OwnerCollection = "users"
	}
	if s.Proration == "" {
		s.Proration = paymentsv1.ProrateNow
	}
}

// Settings returns the stored settings with defaults.
func (b *Billing) Settings() (Settings, error) {
	s := Settings{Reconcile: true}
	if _, err := kvv1.GetObject(b.app, settingsName, &s); err != nil {
		return Settings{}, err
	}
	s.defaults()
	return s, nil
}

// checkProration refuses a proration payments/v1 doesn't have; "" is the default.
func checkProration(p string) error {
	switch p {
	case "", paymentsv1.ProrateNow, paymentsv1.ProrateNextPeriod, paymentsv1.ProrateNone:
		return nil
	}
	return badRequest("proration must be now, next_period or none")
}

// SaveSettings stores s after checking it.
func (b *Billing) SaveSettings(s Settings) error {
	for name, u := range map[string]string{"After paying": s.SuccessURL, "After going back": s.CancelURL} {
		if u == "" {
			continue
		}
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "https" && p.Scheme != "http") || p.Host == "" {
			return &extkit.Error{Code: "bad_request", Message: name + " must be an http(s) address", Status: 400}
		}
	}
	if err := checkProration(s.Proration); err != nil {
		return err
	}
	if s.CheckoutProcessor != "" {
		if _, ok := paymentsv1.Contract.Get(b.app, s.CheckoutProcessor); !ok {
			return &extkit.Error{Code: "bad_request", Message: "no payment processor named " + s.CheckoutProcessor + " is installed", Status: 400}
		}
	}
	if _, err := b.app.FindCollectionByNameOrId(s.OwnerCollection); s.OwnerCollection != "" && err != nil {
		return &extkit.Error{Code: "bad_request", Message: "no collection named " + s.OwnerCollection, Status: 400}
	}
	s.defaults()
	return kvv1.SetObject(b.app, settingsName, s)
}

// checkoutProcessor is the processor that takes new checkouts.
func (b *Billing) checkoutProcessor(s Settings) (paymentsv1.Processor, bool) {
	if s.CheckoutProcessor != "" {
		return paymentsv1.Contract.Get(b.app, s.CheckoutProcessor)
	}
	all := paymentsv1.Contract.All(b.app)
	if len(all) == 1 {
		return all[0], true
	}
	return nil, false
}

// --- settings/v1 section ---------------------------------------------------------------------------------------

type settingsSection struct{ b *Billing }

func (s settingsSection) Info() settingsv1.Info {
	return settingsv1.Info{
		Extension:   Name,
		Title:       "Billing",
		Description: "Who buys, which processor takes checkouts, and where buyers land.",
		Fields: append(s.processorField(),
			settingsv1.Field{Key: "payFirst", Label: "Let visitors buy before they have an account", Type: settingsv1.FieldBool,
				Help: "The purchase goes to the owner with the checkout email, or to the account your app makes for a new buyer (OnOwnerNeeded)."},
			settingsv1.Field{Key: "successUrl", Label: "After paying", Type: settingsv1.FieldURL, Placeholder: "The Application URL",
				Help: "Where the processor sends buyers who paid."},
			settingsv1.Field{Key: "cancelUrl", Label: "After going back", Type: settingsv1.FieldURL, Placeholder: "The Application URL",
				Help: "Where it sends buyers who didn't."},
			settingsv1.Field{Key: "proration", Label: "When a quantity or plan changes", Type: settingsv1.FieldSelect, Options: []settingsv1.Option{
				{Value: paymentsv1.ProrateNow, Label: "Charge or credit the difference now"},
				{Value: paymentsv1.ProrateNextPeriod, Label: "Put the difference on the next invoice"},
				{Value: paymentsv1.ProrateNone, Label: "Charge the new amount from the next period"},
			}, Help: "When the caller doesn't say."},
			settingsv1.Field{Key: "ownerCollection", Label: "Who buys", Type: settingsv1.FieldText, Placeholder: "users",
				Help: "The auth collection whose records buy."},
			settingsv1.Field{Key: "reconcile", Label: "Compare with the processors every day", Type: settingsv1.FieldBool,
				Help: "Reads every item that hasn't ended from its processor at 04:17 UTC and corrects those that are different there."},
		),
	}
}

// processorField picks the processor that takes checkouts. An only processor takes them by itself, so there's nothing
// to pick.
func (s settingsSection) processorField() []settingsv1.Field {
	all := paymentsv1.Contract.All(s.b.app)
	if cur, err := s.b.Settings(); len(all) < 2 && (err != nil || cur.CheckoutProcessor == "") {
		return nil
	}
	none := "None: nobody can check out"
	if len(all) == 1 {
		none = "The only installed processor"
	}
	opts := []settingsv1.Option{{Value: "", Label: none}}
	for _, p := range all {
		label := p.Name()
		if info, err := p.Info(context.Background()); err == nil {
			label = info.Title
			if !info.Configured {
				label += " (not connected)"
			}
		}
		opts = append(opts, settingsv1.Option{Value: p.Name(), Label: label})
	}
	return []settingsv1.Field{{Key: "checkoutProcessor", Label: "New checkouts go to", Type: settingsv1.FieldSelect, Options: opts,
		Help: "Items bought through the others keep renewing there."}}
}

// Notices implements settingsv1.Noticer: each payment processor's settings show the webhook URL to give it.
func (s settingsSection) Notices(ctx context.Context) ([]settingsv1.Notice, error) {
	l, err := api{s.b}.Processors(ctx, extkit.Internal)
	if err != nil {
		return nil, err
	}
	var out []settingsv1.Notice
	for _, p := range l.Processors {
		if page, ok := strings.CutPrefix(p.SetupURL, "#/settings/"); ok {
			out = append(out, settingsv1.Notice{Page: page, Text: "Webhook URL:", Copy: p.WebhookURL})
		}
	}
	return out, nil
}

func (s settingsSection) Get(context.Context) (json.RawMessage, error) {
	cur, err := s.b.Settings()
	if err != nil {
		return nil, err
	}
	return json.Marshal(cur)
}

func (s settingsSection) Save(ctx context.Context, values json.RawMessage) (json.RawMessage, error) {
	var next Settings
	if err := json.Unmarshal(values, &next); err != nil {
		return nil, &extkit.Error{Code: "bad_request", Message: "invalid settings", Status: 400}
	}
	if err := s.b.SaveSettings(next); err != nil {
		return nil, err
	}
	return s.Get(ctx)
}
