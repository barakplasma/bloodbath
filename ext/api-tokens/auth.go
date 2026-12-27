package apitokens

import (
	"context"
	"net/http"
	"net/url"
	apitokensv1 "pocketone.dev/ext/contracts/api-tokens/v1"
	"pocketone.dev/ext/extkit"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// Request store keys set when a request is authenticated by an API token. Extensions that don't import this package
// (remotes' whoami) read them by name.
const (
	RequestKeyInfo   = "api-tokens.info"   // *Info
	RequestKeyScopes = "api-tokens.scopes" // []string (empty: full rights)
	RequestKeyId     = "api-tokens.id"     // string, the token's record id
)

// MiddlewareId is the id of the bearer middleware bound on every route.
const MiddlewareId = "pbTokensAuth"

// LimitMiddlewareId is the id of the middleware that limits the request's account to its token's scopes, right after
// PocketBase loads a JWT.
const LimitMiddlewareId = "pbTokensLimit"

// middleware resolves `Authorization: Bearer pbt_...` to the token's owner before PocketBase's own JWT middleware
// runs (which then sees e.Auth set and does nothing).
func (t *Tokens) middleware() *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id:       MiddlewareId,
		Priority: apis.DefaultLoadAuthTokenMiddlewarePriority - 1,
		Func: func(e *core.RequestEvent) error {
			dropScopeHeaders(e.Request.Header)
			// an in-process request made for a scoped connection (ext/mcp): checked like a scoped token's request
			if limit, ok := ScopesFromContext(e.Request.Context()); ok && (!t.allowsLimit(limit, e) || isTokenMintingPath(e.Request.URL.Path)) {
				return e.ForbiddenError("This connection's scopes ("+strings.Join(limit, ", ")+") don't allow this request.", nil)
			}
			if _, limited := extkit.AuthLimitFrom(e.Request.Context()); limited && isTokenMintingPath(e.Request.URL.Path) {
				return e.ForbiddenError("A request limited to some scopes can't be exchanged for a session.", nil)
			}
			if scopes, limited := fileTokenLimit(e.Request.URL.Query().Get("token")); limited && strings.HasPrefix(e.Request.URL.Path, "/api/backups/") && !t.allowsPath(scopes, e) {
				return e.ForbiddenError("This file token's scopes ("+strings.Join(scopes, ", ")+") don't allow this request.", nil)
			}
			secret := bearer(e)
			if t.prefixOf(secret) == "" {
				return e.Next()
			}
			info, err := t.Verify(secret)
			if err != nil {
				// like an invalid JWT: no auth is loaded, so PocketBase's pbRejectUnknownToken answers 401
				e.App.Logger().Debug("api-tokens: rejected API token", "error", err)
				return e.Next()
			}
			path := e.Request.URL.Path
			if isTokenMintingPath(path) {
				return e.ForbiddenError("API tokens can't be exchanged for other auth tokens.", nil)
			}
			if !audienceAllows(info.Audience, path) {
				return e.ForbiddenError("This API token is bound to another resource ("+info.Audience+").", nil)
			}
			// a token bound to a resource authenticates there whatever its scopes: they limit what the resource does
			// on its behalf (ext/mcp passes them on with WithScopes), not the resource's own endpoint
			if !boundHere(info.Audience, path) && !t.allows(info.Scopes, e) {
				return e.ForbiddenError("This API token's scopes ("+strings.Join(info.Scopes, ", ")+") don't allow this request.", nil)
			}
			e.Auth = info.Owner
			extkit.MarkAuthToken(e.Auth, info.Token.Id, info.Token.GetDateTime("expires").Time())
			e.Set(RequestKeyInfo, info)
			g := info.grant()
			e.Set(apitokensv1.RequestKey, &g)
			e.Set(RequestKeyScopes, info.Scopes)
			e.Set(RequestKeyId, info.Token.Id)
			t.touch(info.Token, e.RealIP())
			return e.Next()
		},
	}
}

// limitMiddleware marks the request's account as limited to its token's or its connection's scopes. What scopes/v1, API
// rules and contracts check goes by it. It runs after PocketBase's JWT middleware and before anything asks.
func (t *Tokens) limitMiddleware() *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id:       LimitMiddlewareId,
		Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 1,
		Func: func(e *core.RequestEvent) error {
			if e.Auth != nil {
				if limit, limited := limitOf(e); limited {
					extkit.LimitAuth(e.Auth, limit)
				}
			}
			return e.Next()
		},
	}
}

// dropScopeHeaders takes X-Token-Scope-* headers off a request. API rules read them before @request.auth.scopes, when
// this extension set them, so a rule that still does must not believe the client.
func dropScopeHeaders(h http.Header) {
	const prefix = "X-Token-Scope-"
	for k := range h {
		if len(k) >= len(prefix) && strings.EqualFold(k[:len(prefix)], prefix) {
			delete(h, k)
		}
	}
}

// audienceAllows: a token bound to a resource URL works only under that URL's path (and the any-token paths).
func audienceAllows(audience, path string) bool {
	if audience == "" {
		return true
	}
	if anyTokenPath(path) {
		return true
	}
	u, err := url.Parse(audience)
	if err != nil {
		return false
	}
	ap := strings.TrimSuffix(u.Path, "/")
	return ap == "" || pathUnder(path, ap)
}

// boundHere: the token is bound to a resource with a path (e.g. https://host/mcp) and the request is under it. A
// resource without a path (the whole host) doesn't count: there the token's scopes still decide.
func boundHere(audience, path string) bool {
	if audience == "" {
		return false
	}
	u, err := url.Parse(audience)
	if err != nil {
		return false
	}
	ap := strings.TrimSuffix(u.Path, "/")
	return ap != "" && pathUnder(path, ap)
}

func bearer(e *core.RequestEvent) string {
	h := e.Request.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return strings.TrimSpace(h)
}

// isTokenMintingPath: routes that would turn a revocable API token into a JWT (which revoking can't reach).
func isTokenMintingPath(path string) bool {
	if !strings.HasPrefix(path, "/api/collections/") {
		return false
	}
	rest := strings.TrimPrefix(path, "/api/collections/")
	_, action, ok := strings.Cut(rest, "/")
	return ok && (action == "auth-refresh" || strings.HasPrefix(action, "impersonate/"))
}

// FromRequest returns the API token a request was authenticated with, or nil (no auth, or a JWT).
func FromRequest(e *core.RequestEvent) *Info {
	i, _ := e.Get(RequestKeyInfo).(*Info)
	return i
}

// WithScopes is api-tokens/v1's [apitokensv1.WithScopes]: it limits in-process requests made with ctx to these scopes, the
// way a token limited to them would be; the tokens middleware refuses requests the scopes don't match (403).
func WithScopes(ctx context.Context, scopes []string) context.Context {
	return apitokensv1.WithScopes(ctx, scopes)
}

// ScopesFromContext returns the scopes set with WithScopes, and whether there are any limits.
func ScopesFromContext(ctx context.Context) ([]string, bool) {
	return apitokensv1.ScopesFromContext(ctx)
}

func requestLimit(e *core.RequestEvent) ([]string, bool) {
	if e.Request == nil {
		return nil, false
	}
	return ScopesFromContext(e.Request.Context())
}
