package apitokens

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/fexpr"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
)

// allows reports whether a token with these scopes may authenticate on this request. No scopes: everywhere.
func (t *Tokens) allows(scopes []string, e *core.RequestEvent) bool {
	if len(scopes) == 0 {
		return true
	}
	if t.allowsPath(scopes, e) {
		return true
	}
	if strings.Contains(strings.ToLower(e.Request.URL.EscapedPath()), "%2f") {
		return false // the router doesn't read it as a "/", so it isn't the records API
	}
	return holdsAny(scopes, t.asked(e.Request.Method, e.Request.URL.Path))
}

// allowsLimit is allows for a WithScopes limit, where no scopes means nothing (not full rights).
func (t *Tokens) allowsLimit(limit []string, e *core.RequestEvent) bool {
	if len(limit) == 0 {
		return anyTokenPath(e.Request.URL.Path)
	}
	return t.allows(limit, e)
}

// holdsAny reports whether the scopes have one of those named, for every value or some.
func holdsAny(scopes, named []string) bool {
	return slices.ContainsFunc(named, func(name string) bool {
		return slices.ContainsFunc(scopes, func(held string) bool { n, _ := granttypesv1.SplitScope(held); return extkit.Covers(n, name) })
	})
}

// asked is the scopes that the API rule for a records API request asks for, none for any other request.
func (t *Tokens) asked(method, path string) []string {
	collection, one, ok := recordsPath(path)
	if !ok {
		return nil
	}
	c, err := t.app.FindCachedCollectionByNameOrId(collection)
	if err != nil {
		return nil // PocketBase answers it
	}
	return ruleScopes(ruleFor(c, method, one))
}

// recordsPath reads /api/collections/{collection}/records and /api/collections/{collection}/records/{id}.
func recordsPath(path string) (collection string, one, ok bool) {
	s := strings.Split(path, "/")
	if len(s) < 5 || len(s) > 6 || s[0] != "" || s[1] != "api" || s[2] != "collections" || s[3] == "" || s[4] != "records" {
		return "", false, false
	}
	if len(s) == 6 && s[5] == "" {
		return "", false, false
	}
	return s[3], len(s) == 6, true
}

func ruleFor(c *core.Collection, method string, one bool) *string {
	switch {
	case !one && (method == http.MethodGet || method == http.MethodHead):
		return c.ListRule
	case !one && method == http.MethodPost:
		return c.CreateRule
	case one && (method == http.MethodGet || method == http.MethodHead):
		return c.ViewRule
	case one && method == http.MethodPatch:
		return c.UpdateRule
	case one && method == http.MethodDelete:
		return c.DeleteRule
	}
	return nil
}

const ruleField = "@request.auth." + scopesv1.Field

// ruleScopes is the scopes an API rule asks for with `@request.auth.scopes ?= "name"`.
func ruleScopes(rule *string) (names []string) {
	if rule == nil || !strings.Contains(*rule, ruleField) {
		return nil
	}
	groups, err := fexpr.Parse(*rule)
	if err != nil {
		return nil
	}
	var walk func(groups []fexpr.ExprGroup)
	walk = func(groups []fexpr.ExprGroup) {
		for _, g := range groups {
			switch item := g.Item.(type) {
			case []fexpr.ExprGroup:
				walk(item)
			case fexpr.Expr:
				left, right := item.Left, item.Right
				if right.Literal == ruleField {
					left, right = right, left
				}
				if left.Literal == ruleField && left.Type == fexpr.TokenIdentifier && item.Op == fexpr.SignAnyEq && right.Type == fexpr.TokenText {
					names = append(names, right.Literal)
				}
			}
		}
	}
	walk(groups)
	return names
}

// reachesByRule is Reaches for API rules: some collection the pattern can mean has a rule that asks for one.
func (t *Tokens) reachesByRule(scopes []string, method, pattern string) bool {
	collection, one, ok := recordsPath(pattern)
	if !ok {
		return false
	}
	var collections []*core.Collection
	if strings.HasPrefix(collection, "{") {
		if err := t.app.CollectionQuery().All(&collections); err != nil {
			t.app.Logger().Error("api-tokens: list collections", "error", err)
		}
	} else if c, err := t.app.FindCachedCollectionByNameOrId(collection); err == nil {
		collections = append(collections, c)
	}
	return slices.ContainsFunc(collections, func(c *core.Collection) bool {
		return holdsAny(scopes, ruleScopes(ruleFor(c, method, one)))
	})
}

// limitOf is the scopes a request is limited to: by its token, by the connection it's made for, and by the request whose
// code makes it.
func limitOf(e *core.RequestEvent) (scopes []string, limited bool) {
	narrow := func(to []string) {
		if limited {
			to = granttypesv1.IntersectScopes(scopes, to)
		}
		scopes, limited = to, true
	}
	if i := FromRequest(e); i != nil && len(i.Scopes) > 0 {
		narrow(i.Scopes)
	}
	if limit, ok := requestLimit(e); ok {
		narrow(limit)
	}
	if limit, ok := extkit.AuthLimitFrom(e.Request.Context()); ok {
		narrow(limit)
	}
	return scopes, limited
}

// limitRealtime keeps realtime connections as limited as the token they're made with, and ends them when the token is
// deleted or changed.
func (t *Tokens) limitRealtime() {
	t.app.OnRealtimeSubscribeRequest().BindFunc(func(e *core.RealtimeSubscribeRequestEvent) error {
		client := extkit.LimitRealtime(e.Client, e.Auth)
		if e.Client != subscriptions.Client(client) {
			e.Client = client
			e.App.SubscriptionsBroker().Register(client) // in place of the one it wraps, under the same id
		}
		if err := e.Next(); err != nil {
			return err
		}
		if id := client.TokenID(); id != "" {
			if _, err := t.Get(id); err != nil { // deleted while the client subscribed
				e.App.SubscriptionsBroker().Unregister(client.Id())
			}
		}
		return nil
	})
	drop := func(app core.App, stale func(*extkit.RealtimeClient) bool) {
		broker := app.SubscriptionsBroker()
		for id, c := range broker.Clients() {
			if client, ok := c.(*extkit.RealtimeClient); ok && stale(client) {
				broker.Unregister(id)
			}
		}
	}
	t.app.OnRecordAfterUpdateSuccess(CollectionId).BindFunc(func(e *core.RecordEvent) error {
		scopes, expires := scopesOf(e.Record), e.Record.GetDateTime("expires").Time()
		drop(e.App, func(c *extkit.RealtimeClient) bool { return c.TokenID() == e.Record.Id && !c.HasLimit(scopes, expires) })
		return e.Next()
	})
	t.app.OnRecordAfterDeleteSuccess(CollectionId).BindFunc(func(e *core.RecordEvent) error {
		drop(e.App, func(c *extkit.RealtimeClient) bool { return c.TokenID() == e.Record.Id })
		return e.Next()
	})
}
