package superdash

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/ui"

	kvv1 "pocketone.dev/ext/contracts/kv/v1"
)

// SwitchPath takes a choice between Superdash and PocketBase's own dashboard, which decides what opens at HomePath.
// Superusers get PocketBase's until they choose Superdash, the app's users the one they sign in to. Superdash's other pages
// open either way.
//
// Superdash's session is a cookie. PocketBase's dashboard keeps its token in the browser's storage, so a request for
// HomePath doesn't say who is signed in there. Its page asks here instead, with the token (stock/main.js). For anyone but
// a superuser the answer also has what that dashboard shows them (stock.go).
const SwitchPath = "/_/switch"

const (
	stockDashboard = "stock"
	stockQuery     = "classic" // HomePath?classic is PocketBase's dashboard this once, whatever the choice; ?classic=choose also chooses it
)

// prefs is what Superdash remembers about an account, in kv/v1.
type prefs struct {
	Dashboard string `json:"dashboard,omitempty"` // Name or stockDashboard, "" before the first choice
}

// prefsName has the collection's id for the app's users, since two collections can have the same record id.
func prefsName(account *core.Record) string {
	if account.IsSuperuser() {
		return "_superdash/prefs/" + account.Id
	}
	return "_superdash/prefs/" + account.Collection().Id + "/" + account.Id
}

// chosen is the dashboard an account chose, "" for none yet.
func (d *dash) chosen(account *core.Record) string {
	var p prefs
	if _, err := kvv1.GetObject(d.app, prefsName(account), &p); err != nil {
		d.app.Logger().Error("superdash: reading an account's choice of dashboard", "error", err)
	}
	return p.Dashboard
}

func (d *dash) prefer(account *core.Record, dashboard string) error {
	var p prefs
	if _, err := kvv1.GetObject(d.app, prefsName(account), &p); err != nil {
		return err
	}
	if p.Dashboard == dashboard {
		return nil
	}
	p.Dashboard = dashboard
	return kvv1.SetObject(d.app, prefsName(account), p)
}

//go:embed stock
var stockFiles embed.FS

// stockExtension adds the way to Superdash to PocketBase's own dashboard.
func stockExtension() (core.UIExtension, error) {
	files, err := fs.Sub(stockFiles, "stock")
	return core.UIExtension{Name: Name, FS: files}, err
}

// hasStock is whether the build has PocketBase's own dashboard.
func hasStock() bool { return ui.DistDirFS != nil }

// opensStock reports whether HomePath is PocketBase's own dashboard for whoever is asking.
func (d *dash) opensStock(e *core.RequestEvent) bool {
	if !hasStock() {
		return false
	}
	if e.Request.URL.Query().Has(stockQuery) || !d.signedIn(e) {
		return true
	}
	if e.Auth.IsSuperuser() {
		return d.chosen(e.Auth) != Name
	}
	return d.chosen(e.Auth) == stockDashboard // they have a session here, so they signed in to Superdash
}

// switchDashboard saves a choice. Superdash's button sends a form. PocketBase's dashboard sends its token in the
// Authorization header, with a choice or to ask for the saved one, and is told whether to open Superdash; the token is
// then Superdash's session too. Before anyone has signed in there, it asks whose accounts can. With ask=menu it only asks
// what to show, whatever the choice.
func (d *dash) switchDashboard(e *core.RequestEvent) error {
	to := e.Request.PostFormValue("to")
	token := e.Request.Header.Get("Authorization")
	if token == "" {
		if e.Request.PostFormValue("ask") == "sign-in" {
			return d.json(e, map[string]any{"signIn": d.signInNames()})
		}
		if to == stockDashboard && d.signedIn(e) {
			if err := d.prefer(e.Auth, to); err != nil {
				return e.InternalServerError("", err)
			}
		}
		return e.Redirect(http.StatusSeeOther, HomePath)
	}
	if len(token) > 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = token[7:]
	}
	// not e.Auth: that can also be from an API token limited to a few scopes
	rec, err := d.app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	if err != nil {
		return e.UnauthorizedError("", err)
	}
	if !d.allows(rec.Collection()) {
		return e.ForbiddenError("This account can't use the dashboard.", nil)
	}
	if to == Name || to == stockDashboard {
		if err := d.prefer(rec, to); err != nil {
			return e.InternalServerError("", err)
		}
	}
	menu := e.Request.PostFormValue("ask") == "menu"
	if !menu && d.chosen(rec) == Name {
		setSession(e, token, int(rec.Collection().AuthToken.Duration))
		return d.json(e, map[string]any{"superdash": true})
	}
	answer := map[string]any{"superdash": false}
	if rec.IsSuperuser() {
		if !menu {
			return d.json(e, answer)
		}
	} else if err := d.limited(e, rec, answer); err != nil {
		return e.InternalServerError("", err)
	}
	return d.withMenu(e, rec, answer)
}

func (d *dash) json(e *core.RequestEvent, answer map[string]any) error {
	e.Response.Header().Set("Cache-Control", "no-store")
	return e.JSON(http.StatusOK, answer)
}
