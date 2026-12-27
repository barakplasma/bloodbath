package superdash

import (
	"cmp"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	"pocketone.dev/ext/extkit"
)

// PocketBase's own dashboard for the app's users. It's made for superusers: it reads every collection and the settings,
// which the API gives nobody else. For the others stock/main.js shows what limited answers here, and they read and change
// records through PocketBase's records API, whose rules decide. Nothing here gives anyone a right.

// stockRoutes are what superusers' screens in PocketBase's dashboard need (stock/main.js, and the Roles extension's): what
// the app's pages name and whose accounts can sign in, and the switch for the second.
func (d *dash) stockRoutes(se *core.ServeEvent) {
	routes := extkit.ExtRoutes(se, Name)
	routes.GET("/access", func(e *core.RequestEvent) error {
		e.Request = e.Request.Clone(e.Request.Context())
		e.Request.URL.Path = "/_/application/access"
		return d.serve(e)
	})
	routes.POST("/access", func(e *core.RequestEvent) error {
		var asked struct {
			Collection string `json:"collection" form:"collection"`
			On         bool   `json:"on" form:"on"`
		}
		if err := e.BindBody(&asked); err != nil {
			return e.BadRequestError("", err)
		}
		c, err := e.App.FindCachedCollectionByNameOrId(asked.Collection)
		if err != nil || !c.IsAuth() || c.Name == core.CollectionNameSuperusers {
			return e.BadRequestError("Choose a collection of the app's accounts.", err)
		}
		if err := SetSignIn(e.App, c, asked.On); err != nil {
			return e.InternalServerError("", err)
		}
		return e.NoContent(http.StatusNoContent)
	})
}

// signInNames are the collections whose accounts can sign in besides superusers, in the order they were let in.
func (d *dash) signInNames() []string {
	names := []string{}
	for _, id := range d.audience() {
		if c, err := d.app.FindCachedCollectionByNameOrId(id); err == nil {
			names = append(names, c.Name)
		}
	}
	return names
}

// limited adds what PocketBase's dashboard shows an account that isn't a superuser: the app's name and color,
// and the collections whose rules don't rule the account out.
func (d *dash) limited(e *core.RequestEvent, account *core.Record, answer map[string]any) error {
	asked, err := e.RequestInfo()
	if err != nil {
		return err
	}
	info := &core.RequestInfo{Auth: account, Method: asked.Method, Context: asked.Context, Query: map[string]string{}, Headers: asked.Headers, Body: map[string]any{}}
	all, err := d.app.FindAllCollections()
	if err != nil {
		return err
	}
	shown := []map[string]any{}
	for _, c := range all {
		may := func(rule *string) bool {
			ok, err := mayPass(d.app, info, c, rule)
			if err != nil {
				d.app.Logger().Warn("superdash: a rule that can't be read", "collection", c.Name, "error", err)
			}
			return ok
		}
		if c.System || !may(c.ListRule) {
			continue
		}
		// each property is named on purpose: rules, indexes, a view's query, hidden fields, and token and OAuth2 settings
		// stay with superusers
		shown = append(shown, map[string]any{
			"id": c.Id, "name": c.Name, "type": c.Type, "system": false, "created": c.Created, "updated": c.Updated, "indexes": []string{},
			"fields": slices.DeleteFunc(slices.Clone(c.Fields), func(f core.Field) bool { return f.GetHidden() }),
			"can":    map[string]bool{"create": may(c.CreateRule), "update": may(c.UpdateRule), "delete": may(c.DeleteRule)},
		})
	}
	meta := d.app.Settings().Meta
	answer["settings"] = map[string]any{"meta": map[string]any{"appName": meta.AppName, "accentColor": meta.AccentColor}}
	answer["collections"] = shown
	answer["account"] = d.shownAs(account)
	return nil
}

// shownAs is how both dashboards show who is signed in: the account's name, what it is, and its email address. A superuser's
// name is the address. What another account is, is its roles, or without any its collection.
func (d *dash) shownAs(account *core.Record) map[string]any {
	email := account.Email()
	name := cmp.Or(email, account.GetString("username"), account.Id)
	if account.IsSuperuser() {
		return map[string]any{"name": name, "type": "Superuser", "email": email}
	}
	kind := account.Collection().Name
	if roles, ok := rolesv1.Contract.Of(d.app); ok {
		labels, err := roles.Labels(d.app, account)
		if err != nil {
			d.app.Logger().Error("superdash: reading an account's roles", "error", err)
		}
		kind = cmp.Or(strings.Join(labels, ", "), kind)
	}
	return map[string]any{"name": cmp.Or(strings.TrimSpace(account.GetString("name")), name), "type": kind, "email": email}
}

// withMenu answers with what's in answer and Superdash's menu for the account, which decides what of the app's own screens
// PocketBase's dashboard has for it. The page pages/classic.ts makes the menu, with the code that draws Superdash's sidebar.
func (d *dash) withMenu(e *core.RequestEvent, account *core.Record, answer map[string]any) error {
	text, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	e.Auth = account
	e.Request = e.Request.Clone(e.Request.Context())
	e.Request.Method, e.Request.URL.Path = http.MethodGet, HomePath+"classic"
	return d.open(e, string(text))
}

// mayPass reports whether a rule can let the account do something: false when what the rule says about the account alone
// refuses it, whatever the record. That's for what to show. The API checks the whole rule.
func mayPass(app core.App, info *core.RequestInfo, c *core.Collection, rule *string) (bool, error) {
	if rule == nil {
		return false, nil
	}
	for _, part := range conditions(*rule) {
		if c.IsAuth() && c.Id != info.Auth.Collection().Id && ownAccount.MatchString(part) {
			return false, nil // PocketBase's rule for users to begin with: their own record, so nobody's from another collection
		}
		if !aboutAccount(part) {
			continue
		}
		// it names no record field, so any record will do
		if ok, err := app.CanAccessRecord(info.Auth, info, &part); !ok || err != nil {
			return false, err
		}
	}
	return true, nil
}

// conditions splits a rule at the && that aren't in parentheses. One with a || outside them stays whole.
func conditions(rule string) []string {
	var parts []string
	depth, start, quote := 0, 0, byte(0)
	for i := 0; i < len(rule); i++ {
		c := rule[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/' && strings.HasPrefix(rule[i:], "//"): // a comment, up to the end of its line
			return []string{rule}
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(rule[i:], "||"):
			return []string{rule}
		case depth == 0 && strings.HasPrefix(rule[i:], "&&"):
			parts = append(parts, rule[start:i])
			i++
			start = i + 1
		}
	}
	return append(parts, rule[start:])
}

var (
	ruleText   = regexp.MustCompile(`"(\\.|[^"\\])*"|'(\\.|[^'\\])*'`)
	ownAccount = regexp.MustCompile(`^[\s(]*(id\s*=\s*@request\.auth\.id|@request\.auth\.id\s*=\s*id)[\s)]*$`)
	ruleName   = regexp.MustCompile(`[@A-Za-z_][\w.:@]*`)
)

// aboutAccount reports whether a condition names only fields of the signed-in account, and the way it asks: a rule for a
// first sign-in with OAuth2 (@request.context = "oauth2") is no use in the dashboard.
func aboutAccount(condition string) bool {
	names := ruleName.FindAllString(ruleText.ReplaceAllString(condition, " 0 "), -1)
	return len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool {
		return !strings.HasPrefix(n, "@request.auth.") && !slices.Contains([]string{"@request.context", "true", "false", "null"}, n)
	})
}
