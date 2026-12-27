package client

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	"pocketone.dev/ext/multisite"
)

// clientIP is the host's idea of a request's client: its gates know the proxies in front of it.
func clientIP(h *multisite.Host) func(*http.Request) netip.Addr {
	if gate, ok := multisite.HostGate(h).(multisite.ClientIPResolver); ok {
		return gate.ClientIP
	}
	return nil // the peer
}

// reportTraffic sends what the edge served to the mothership (edge.traffic/v1) until ctx ends: its counts every
// trafficv1.ReportEvery and, while the answers say someone is watching, a sample every trafficv1.SampleEvery. What
// doesn't get through is lost: the next one holds the next window.
func (c *Client) reportTraffic(ctx context.Context) {
	report, sample := time.NewTicker(trafficv1.ReportEvery), time.NewTicker(trafficv1.SampleEvery)
	defer report.Stop()
	defer sample.Stop()
	failing := false
	for {
		op, in := "report", any(nil)
		select {
		case <-ctx.Done():
			return
		case <-report.C:
			in = c.traffic.TakeCounts()
		case <-sample.C:
			s, ok := c.traffic.TakeSample()
			if !ok {
				continue
			}
			op, in = "sample", s
		}
		var res trafficv1.Result
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.callAs(cctx, trafficv1.W.Client, op, in, &res)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil && !failing { // once, not every few seconds: an older mothership doesn't have the contract
			c.log.Warn("mothership: traffic not reported; trying again quietly", "error", err)
		}
		failing = err != nil
		c.traffic.Watch(err == nil && res.Watched)
	}
}
