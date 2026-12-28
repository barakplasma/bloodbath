package extkit

import (
	"context"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// limitKey keeps a limit on the record it limits. PocketBase leaves keys that start like this out of what it saves,
// exports and sends.
const limitKey = "@pbInternalPocketOneScopes"

// LimitAuth marks a request's signed-in account as limited to these scopes: the request came with an API token, or from
// a connected app, that may do only part of what the account may. ext/api-tokens calls it on every such request. The
// mark is on this copy of the record, so it goes where the request's account goes; the same account loaded again isn't
// limited. A second call replaces the limit.
func LimitAuth(auth *core.Record, scopes []string) {
	auth.SetRaw(limitKey, append([]string{}, scopes...))
}

// AuthLimit is the scopes auth is limited to, and whether it's limited at all. No scopes and limited: it may do nothing
// that takes a scope.
func AuthLimit(auth *core.Record) (scopes []string, limited bool) {
	if auth == nil {
		return nil, false
	}
	scopes, limited = auth.GetRaw(limitKey).([]string)
	return slices.Clone(scopes), limited
}

// tokenKey keeps the API token a request came with on its account, beside the limit.
const tokenKey = "@pbInternalPocketOneToken"

type authToken struct {
	id      string
	expires time.Time
}

// MarkAuthToken notes on a request's signed-in account that it came with this API token, for what outlasts the request
// ([RealtimeClient]). expires is zero for a token that doesn't expire.
func MarkAuthToken(auth *core.Record, id string, expires time.Time) {
	auth.SetRaw(tokenKey, authToken{id, expires})
}

type limitCtx struct{}

// WithAuthLimit is for a request that an extension makes inside the app for auth, with a new session of its own: it
// passes on what auth is limited to, so the account is limited the same there. The request itself isn't refused
// anywhere, as one with the token would be.
func WithAuthLimit(ctx context.Context, auth *core.Record) context.Context {
	if scopes, limited := AuthLimit(auth); limited {
		return context.WithValue(ctx, limitCtx{}, scopes)
	}
	return ctx
}

// AuthLimitFrom is what [WithAuthLimit] passed on, and whether it did.
func AuthLimitFrom(ctx context.Context) (scopes []string, limited bool) {
	scopes, limited = ctx.Value(limitCtx{}).([]string)
	return slices.Clone(scopes), limited
}
