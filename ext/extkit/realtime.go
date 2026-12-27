package extkit

import (
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
)

// RealtimeClient is a realtime client whose account stays as limited as the request that subscribed. PocketBase puts the
// account's record on its clients again each time the record is saved, and that record has no limit ([LimitAuth]), or has
// the one of the request that saved it. When the request came with an API token that expires, the client is a guest from
// then on.
type RealtimeClient struct {
	subscriptions.Client

	mu      sync.Mutex
	scopes  []string
	limited bool
	token   authToken
	from    *core.Record // the client's account as PocketBase keeps it
	auth    *core.Record // and as it's limited
}

// LimitRealtime returns client as limited as auth, the account of the request that subscribes with it (nil for a guest).
// Register what it returns with the app's broker. A client that is one already gets the new limit.
func LimitRealtime(client subscriptions.Client, auth *core.Record) *RealtimeClient {
	c, ok := client.(*RealtimeClient)
	if !ok {
		c = &RealtimeClient{Client: client}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scopes, c.limited = AuthLimit(auth)
	c.token = authToken{}
	if auth != nil {
		c.token, _ = auth.GetRaw(tokenKey).(authToken)
	}
	c.from, c.auth = nil, nil
	return c
}

// Get implements [subscriptions.Client].
func (c *RealtimeClient) Get(key string) any {
	v := c.Client.Get(key)
	record, ok := v.(*core.Record)
	if key != apis.RealtimeClientAuthKey || !ok || record == nil {
		return v
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.token.expires.IsZero() && !c.token.expires.After(time.Now()) {
		return nil
	}
	if c.from != record {
		c.from, c.auth = record, record.Clone()
		c.auth.SetRaw(limitKey, nil)
		c.auth.SetRaw(tokenKey, nil)
		if c.limited {
			LimitAuth(c.auth, c.scopes)
		}
	}
	return c.auth
}

// TokenID is the API token the client subscribed with, or "".
func (c *RealtimeClient) TokenID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token.id
}

// HasLimit reports whether the client is limited to exactly these scopes, or not limited when there are none, until
// expires.
func (c *RealtimeClient) HasLimit(scopes []string, expires time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limited == (len(scopes) > 0) && slices.Equal(c.scopes, scopes) && c.token.expires.Truncate(time.Millisecond).Equal(expires.Truncate(time.Millisecond)) // the database keeps milliseconds
}
