package edge

import (
	"bufio"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"sync"
	"time"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	wrapv1 "pocketone.dev/ext/contracts/http/wrap/v1"
	"pocketone.dev/ext/multisite"
)

// maxValues is how many different hostnames, addresses or countries are counted in one window. Beyond it only
// those already seen are, so a scan of made-up hostnames can't fill memory.
const maxValues = 10000

var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)

// Traffic counts the requests that enter this edge and, while the fleet is watched, samples them: the edge's side of
// edge.traffic/v1. Wrap the host's handler with it; whatever follows the fleet's manager takes the counts and samples
// and sends them (ext/mothership/client does). A request another edge forwarded here isn't counted: it was where it
// entered.
type Traffic struct {
	// Self is this edge's id.
	Self string
	// ClientIP is a request's client (the host's gate, multisite.HostGate, knows it behind a trusted proxy). nil, or
	// the zero Addr: the peer.
	ClientIP func(*http.Request) netip.Addr
	// ForwardedByHeader marks a request another edge forwarded (default "X-Edge-Forwarded-By", as [RouterConfig]'s).
	ForwardedByHeader string

	mu        sync.Mutex
	since     time.Time // the counts' window
	requests  int
	errors    int
	hosts     map[string]int
	ips       map[string]int
	countries map[string]int

	watched  bool
	sampled  time.Time // the sample's window
	total    int
	servedBy map[string]int
	ok, bad  reservoir // status under 500, and 500 and up
}

var _ wrapv1.Wrapper = (*Traffic)(nil)

// NewTraffic counts for the edge named self.
func NewTraffic(self string) *Traffic {
	t := &Traffic{Self: self}
	t.resetCounts(time.Now())
	return t
}

func (t *Traffic) resetCounts(now time.Time) {
	t.since, t.requests, t.errors = now, 0, 0
	t.hosts, t.ips, t.countries = map[string]int{}, map[string]int{}, map[string]int{}
}

func (t *Traffic) resetSample(now time.Time) {
	t.sampled, t.total, t.servedBy, t.ok, t.bad = now, 0, map[string]int{}, reservoir{}, reservoir{}
}

// Wrap implements http.wrap/v1's Wrapper.
func (t *Traffic) Wrap(next http.Handler) http.Handler {
	forwardedBy := t.ForwardedByHeader
	if forwardedBy == "" {
		forwardedBy = "X-Edge-Forwarded-By"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(forwardedBy) != "" {
			next.ServeHTTP(w, r)
			return
		}
		ctx, mark := WithMark(r.Context())
		r = r.WithContext(ctx)
		sw := &statusWriter{ResponseWriter: w}
		start := time.Now()
		defer func() { t.record(r, sw.status(), mark, start, time.Now()) }() // a cut-off response panics; count it too
		next.ServeHTTP(sw, r)
	})
}

func (t *Traffic) record(r *http.Request, status int, mark *Mark, start, end time.Time) {
	host := multisite.NormalizeHost(r.Host)
	peer := multisite.PeerAddr(r)
	ip, country := peer, ""
	if t.ClientIP != nil {
		if a := t.ClientIP(r); a.IsValid() && a != peer {
			// the peer is a proxy the host trusts, so its word on the country counts too
			ip = a
			if c := r.Header.Get("CF-IPCountry"); countryRe.MatchString(c) && c != "XX" { // XX: Cloudflare doesn't know
				country = c
			}
		}
	}
	req := trafficv1.Request{At: end.UTC(), ServedBy: t.Self, Status: status, MS: end.Sub(start).Milliseconds()}
	if mark.To != "" {
		req.ServedBy, req.ForwardMS = mark.To, end.Sub(mark.Start).Milliseconds()
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.requests++
	if status >= 500 {
		t.errors++
	}
	count(t.hosts, host)
	count(t.ips, ip.String())
	if country != "" {
		count(t.countries, country)
	}
	if !t.watched {
		return
	}
	t.total++
	t.servedBy[req.ServedBy]++
	if status >= 500 {
		t.bad.add(req)
	} else {
		t.ok.add(req)
	}
}

func count(m map[string]int, v string) {
	if _, seen := m[v]; seen || len(m) < maxValues {
		m[v]++
	}
}

// TakeCounts returns what entered since the last call, and starts the next window.
func (t *Traffic) TakeCounts() trafficv1.Counts {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	c := trafficv1.Counts{Edge: t.Self, Since: t.since.UTC(), Until: now.UTC(), Requests: t.requests, Errors: t.errors,
		Hosts: top(t.hosts), IPs: top(t.ips), Countries: top(t.countries)}
	t.resetCounts(now)
	return c
}

// Watch starts or stops sampling: the answer to a report or a sample said whether anyone is watching.
func (t *Traffic) Watch(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if on && !t.watched {
		t.resetSample(time.Now())
	}
	t.watched = on
}

// TakeSample returns what entered since the last sample; ok is false while nobody watches.
func (t *Traffic) TakeSample() (s trafficv1.Sample, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.watched {
		return trafficv1.Sample{}, false
	}
	now := time.Now()
	s = trafficv1.Sample{Edge: t.Self, Since: t.sampled.UTC(), Until: now.UTC(), Total: t.total, ServedBy: t.servedBy,
		Requests: append(t.bad.kept, t.ok.kept...)}
	t.resetSample(now)
	return s, true
}

// reservoir keeps up to half a sample's requests, each one it saw equally likely.
type reservoir struct {
	kept []trafficv1.Request
	seen int
}

func (s *reservoir) add(r trafficv1.Request) {
	const size = trafficv1.MaxRequests / 2
	s.seen++
	if len(s.kept) < size {
		s.kept = append(s.kept, r)
	} else if i := rand.IntN(s.seen); i < size {
		s.kept[i] = r
	}
}

// top is m's most frequent values, most first.
func top(m map[string]int) []trafficv1.Count {
	out := make([]trafficv1.Count, 0, len(m))
	for v, n := range m {
		out = append(out, trafficv1.Count{Value: v, Requests: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests != out[j].Requests {
			return out[i].Requests > out[j].Requests
		}
		return out[i].Value < out[j].Value
	})
	return out[:min(len(out), trafficv1.MaxTop)]
}

// statusWriter remembers the response's status. Flush, Hijack and http.ResponseController keep working.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 && (code >= 200 || code == http.StatusSwitchingProtocols) { // other 1xx come before the answer
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) status() int {
	if w.code == 0 {
		return http.StatusOK // net/http's, when the handler sets none
	}
	return w.code
}

func (w *statusWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
