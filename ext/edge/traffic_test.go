package edge

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
)

func hit(h http.Handler, host string, header map[string]string) {
	r := httptest.NewRequest("GET", "http://"+host+"/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	for k, v := range header {
		r.Header.Set(k, v)
	}
	h.ServeHTTP(httptest.NewRecorder(), r)
}

// A handler between the counter and the router may attach a Mark too (for its own timing headers).
func TestTrafficSeesForwardsUnderAnotherMark(t *testing.T) {
	tr := NewTraffic("lax-1")
	tr.ForwardedByHeader = "X-Acme-By"
	tr.Watch(true)
	h := tr.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, _ := WithMark(r.Context())
		m := MarkFrom(ctx)
		m.Start, m.To = time.Now(), "sgp-1"
	}))
	hit(h, "a.test", nil)
	hit(h, "a.test", map[string]string{"X-Acme-By": "ams-1"}) // counted at ams-1
	s, _ := tr.TakeSample()
	if s.Total != 1 || s.ServedBy["sgp-1"] != 1 {
		t.Fatalf("sample: %+v", s)
	}
}

func TestTrafficCounts(t *testing.T) {
	tr := NewTraffic("lax-1")
	tr.ClientIP = func(r *http.Request) netip.Addr {
		a, _ := netip.ParseAddr(r.Header.Get("CF-Connecting-IP"))
		return a
	}
	h := tr.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "bad.test" {
			w.WriteHeader(502)
		}
	}))
	hit(h, "a.test:8080", map[string]string{"CF-Connecting-IP": "203.0.113.7", "CF-IPCountry": "JP"})
	hit(h, "a.test", map[string]string{"CF-IPCountry": "FR"}) // the peer isn't a trusted proxy: not believed
	hit(h, "bad.test", nil)
	hit(h, "a.test", map[string]string{"X-Edge-Forwarded-By": "sgp-1"}) // counted at sgp-1

	c := tr.TakeCounts()
	if c.Edge != "lax-1" || c.Requests != 3 || c.Errors != 1 || c.Until.Before(c.Since) {
		t.Fatalf("counts: %+v", c)
	}
	if len(c.Hosts) != 2 || c.Hosts[0] != (trafficv1.Count{Value: "a.test", Requests: 2}) {
		t.Fatalf("hosts: %+v", c.Hosts)
	}
	if len(c.IPs) != 2 || c.IPs[0] != (trafficv1.Count{Value: "10.0.0.1", Requests: 2}) {
		t.Fatalf("ips: %+v", c.IPs)
	}
	if len(c.Countries) != 1 || c.Countries[0].Value != "JP" {
		t.Fatalf("countries: %+v", c.Countries)
	}
	if c = tr.TakeCounts(); c.Requests != 0 || len(c.Hosts) != 0 {
		t.Fatalf("the next window starts empty: %+v", c)
	}
}

func TestTrafficSample(t *testing.T) {
	tr := NewTraffic("lax-1")
	h := tr.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "bad.test":
			w.WriteHeader(500)
		case "away.test": // as Router.Forward marks it
			m := MarkFrom(r.Context())
			m.To, m.Start = "sgp-1", time.Now()
			w.WriteHeader(201)
		}
	}))
	hit(h, "a.test", nil)
	if _, ok := tr.TakeSample(); ok {
		t.Fatal("a sample while nobody watches")
	}
	tr.Watch(true)
	for range 200 {
		hit(h, "a.test", nil)
	}
	hit(h, "bad.test", nil)
	hit(h, "away.test", nil)
	s, ok := tr.TakeSample()
	if !ok || s.Total != 202 || s.ServedBy["lax-1"] != 201 || s.ServedBy["sgp-1"] != 1 {
		t.Fatalf("sample: ok %v, %+v", ok, s)
	}
	if len(s.Requests) != 1+trafficv1.MaxRequests/2 || s.Requests[0].Status != 500 {
		t.Fatalf("want the error and half of MaxRequests others, got %d, first %+v", len(s.Requests), s.Requests[0])
	}
	if s, _ = tr.TakeSample(); s.Total != 0 || len(s.Requests) != 0 {
		t.Fatalf("the next window starts empty: %+v", s)
	}
}

func TestTrafficKeepsFlush(t *testing.T) {
	h := NewTraffic("lax-1").Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		if _, ok := w.(http.Flusher); !ok {
			t.Error("no Flusher")
		}
	}))
	hit(h, "a.test", nil)
}
