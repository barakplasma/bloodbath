package oauthserver

import (
	"net/http"
	"net/netip"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// The device and register endpoints save a row for a caller who hasn't signed in, so both are limited: per client IP,
// in how many rows there may be, and in what a row may hold.
const (
	startWindow = deviceTTL // the per-IP limits count over this window

	maxDevicesPerIP = 30   // device codes one client IP may start per window
	maxDevices      = 1000 // unexpired device codes at once

	// Hosted MCP clients register for many people from a few addresses, so this one is higher.
	maxRegistrationsPerIP = 60
	// maxUnusedClients is how many self-registered clients nobody has approved yet are kept. Another registration
	// removes the oldest of them rather than being refused, so new clients can always connect.
	maxUnusedClients = 1000

	maxResourceLen     = 500  // a resource (a URL on this server)
	maxScopeLen        = 3000 // a device request's scope parameter
	maxRedirectURIsLen = 4096 // all redirect URIs of a self-registered client together
)

// clientIP is the key the per-IP limits count by: the client's address, or its /64 network for IPv6, where one client
// usually has the whole /64.
func clientIP(e *core.RequestEvent) string {
	raw := e.RealIP()
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return raw
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}

// tooManyRequests answers a request over a limit.
func tooManyRequests(e *core.RequestEvent, status int, desc string) error {
	e.Response.Header().Set("Retry-After", "60")
	return oauthError(e, status, "temporarily_unavailable", desc)
}

// saveDevice saves a new device row if the limits allow it. A non-zero status is the refusal to answer, with desc.
// Starts run one at a time, so parallel requests can't pass a limit together.
func (s *Server) saveDevice(ip string, rec *core.Record) (status int, desc string, err error) {
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()
	if s.deviceStarts.blocked(ip) {
		return http.StatusTooManyRequests, "too many device codes requested; wait a few minutes and try again", nil
	}
	n, err := s.countDevices()
	if err != nil {
		return 0, "", err
	}
	if n >= s.maxDevices {
		return http.StatusServiceUnavailable, "too many devices are waiting to connect; wait a few minutes and try again", nil
	}
	// expired rows go as new ones come, so between two runs of the cleanup job they don't pile up either
	if err := s.deleteExpired(); err != nil {
		return 0, "", err
	}
	if err := s.app.Save(rec); err != nil {
		return 0, "", err
	}
	s.deviceStarts.add(ip)
	return 0, "", nil
}

// countDevices counts the unexpired device rows. The upper bound keeps the index on expires from walking every
// refresh token, which expire much later.
func (s *Server) countDevices() (int, error) {
	now := s.cfg.Now().UTC()
	from, _ := types.ParseDateTime(now)
	to, _ := types.ParseDateTime(now.Add(deviceTTL + time.Second))
	var n int
	err := s.app.DB().Select("count(*)").From(CodesCollection).Where(dbx.And(
		dbx.NewExp("expires >= {:from} AND expires <= {:to}", dbx.Params{"from": from.String(), "to": to.String()}),
		dbx.HashExp{"kind": KindDevice})).Row(&n)
	return n, err
}

// dropUnusedClients removes the oldest self-registered clients nobody has approved, keeping the newest keep.
func (s *Server) dropUnusedClients(keep int) error {
	_, err := s.app.NonconcurrentDB().NewQuery("DELETE FROM {{" + ClientsCollection + "}} WHERE [[unused]] = TRUE AND [[id]] NOT IN " +
		"(SELECT [[id]] FROM {{" + ClientsCollection + "}} WHERE [[unused]] = TRUE ORDER BY [[created]] DESC, [[rowid]] DESC LIMIT {:keep})").
		Bind(dbx.Params{"keep": keep}).Execute()
	return err
}

// markUsed keeps a self-registered client for good: someone approved it.
func (s *Server) markUsed(c *Client) error {
	if !c.Dynamic {
		return nil
	}
	_, err := s.app.NonconcurrentDB().Update(ClientsCollection, dbx.Params{"unused": false},
		dbx.HashExp{"client_id": c.Id, "unused": true}).Execute()
	return err
}
