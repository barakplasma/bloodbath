package oauthserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// trustIPHeader makes the app read the client IP from X-Test-IP, so a test can be many clients.
func trustIPHeader(t *testing.T, e *env) {
	t.Helper()
	s := e.app.Settings()
	s.TrustedProxy.Headers = []string{"X-Test-IP"}
	if err := e.app.Save(s); err != nil {
		t.Fatal(err)
	}
}

// parallel posts n bodies at once (body and ip per request) and counts the answers by status.
func parallel(t *testing.T, n int, target, contentType string, body, ip func(i int) string) map[int]int {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 32}, Timeout: 30 * time.Second}
	var mu sync.Mutex
	got := map[int]int{}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			req, _ := http.NewRequest(http.MethodPost, target, strings.NewReader(body(i)))
			req.Header.Set("Content-Type", contentType)
			req.Header.Set("X-Test-IP", ip(i))
			res, err := client.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			if res.StatusCode >= 429 && res.Header.Get("Retry-After") == "" {
				t.Errorf("%d without Retry-After", res.StatusCode)
			}
			mu.Lock()
			got[res.StatusCode]++
			mu.Unlock()
		})
	}
	close(start)
	wg.Wait()
	return got
}

func startDevices(t *testing.T, e *env, n int, ip func(i int) string) map[int]int {
	t.Helper()
	form := url.Values{"client_id": {CLIClientId}}.Encode()
	return parallel(t, n, e.url+devicePath, "application/x-www-form-urlencoded", func(int) string { return form }, ip)
}

func rows(t *testing.T, e *env, collection string, where dbx.HashExp) int {
	t.Helper()
	n, err := e.app.CountRecords(collection, where)
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func sameIP(int) string { return "203.0.113.7" }

func TestDeviceLimitPerIP(t *testing.T) {
	e := newEnv(t, Config{})
	trustIPHeader(t, e)
	got := startDevices(t, e, 3*maxDevicesPerIP, sameIP)
	if got[200] != maxDevicesPerIP || got[429] != 2*maxDevicesPerIP {
		t.Fatalf("answers %v", got)
	}
	if n := rows(t, e, CodesCollectionId, dbx.HashExp{"kind": KindDevice}); n != maxDevicesPerIP {
		t.Fatalf("%d rows, want %d", n, maxDevicesPerIP)
	}
	// another client isn't affected; the addresses of one IPv6 /64 are one client
	if got := startDevices(t, e, 1, func(int) string { return "203.0.113.8" }); got[200] != 1 {
		t.Fatalf("another IP: %v", got)
	}
	got = startDevices(t, e, 2*maxDevicesPerIP, func(i int) string { return fmt.Sprintf("2001:db8:1:2::%x", i+1) })
	if got[200] != maxDevicesPerIP || got[429] != maxDevicesPerIP {
		t.Fatalf("one /64: %v", got)
	}
}

func TestDeviceLimitOverall(t *testing.T) {
	var ahead atomic.Int64
	e := newEnv(t, Config{Now: func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }})
	trustIPHeader(t, e)
	e.srv.maxDevices = 40
	// a refresh token isn't a device row and doesn't count
	seedCode(t, e, KindRefresh, "keep", map[string]any{"expires": time.Now().Add(time.Hour).UTC()})
	ips := func(i int) string { return fmt.Sprintf("198.51.100.%d", i+1) }
	if got := startDevices(t, e, 120, ips); got[200] != 40 || got[503] != 80 {
		t.Fatalf("answers %v", got)
	}
	// once they expire there's room again, and starting one removes the expired rows
	ahead.Store(int64(deviceTTL + time.Minute))
	if got := startDevices(t, e, 1, ips); got[200] != 1 {
		t.Fatalf("after expiry: %v", got)
	}
	if n := rows(t, e, CodesCollectionId, dbx.HashExp{"kind": KindDevice}); n != 1 {
		t.Fatalf("%d device rows left, want 1", n)
	}
	if n := rows(t, e, CodesCollectionId, dbx.HashExp{"kind": KindRefresh}); n != 1 {
		t.Fatalf("refresh token rows: %d, want 1", n)
	}
}

func TestDeviceStoredValues(t *testing.T) {
	e := newEnv(t, Config{})
	post := func(extra url.Values) (int, map[string]any) {
		form := url.Values{"client_id": {CLIClientId}}
		for k, v := range extra {
			form[k] = v
		}
		return postForm(t, e.url+devicePath, form)
	}
	long := e.url + "/mcp?x=" + strings.Repeat("a", maxResourceLen)
	if st, b := post(url.Values{"resource": {long}}); st != 400 || b["error"] != "invalid_target" {
		t.Fatalf("long resource: %d %v", st, b)
	}
	if st, b := post(url.Values{"scope": {strings.Repeat("deploy ", maxScopeLen)}}); st != 400 || b["error"] != "invalid_scope" {
		t.Fatalf("long scope: %d %v", st, b)
	}
	if n := rows(t, e, CodesCollectionId, dbx.HashExp{"kind": KindDevice}); n != 0 {
		t.Fatalf("refused requests saved %d rows", n)
	}
	if st, b := post(url.Values{"resource": {e.url + "/mcp"}, "scope": {"deploy deploy offline_access"}}); st != 200 {
		t.Fatalf("normal request: %d %v", st, b)
	}
	rec, err := e.app.FindFirstRecordByData(CodesCollectionId, "kind", KindDevice)
	if err != nil {
		t.Fatal(err)
	}
	var scopes []string
	_ = rec.UnmarshalJSONField("scopes", &scopes)
	if len(scopes) != 1 || scopes[0] != "deploy" {
		t.Fatalf("scopes stored: %v", scopes)
	}
}

func registerBody(i int) string {
	return fmt.Sprintf(`{"client_name":"c%d","redirect_uris":["http://127.0.0.1/cb"]}`, i)
}

func TestRegisterLimitPerIP(t *testing.T) {
	e := newEnv(t, Config{DynamicRegistration: true})
	trustIPHeader(t, e)
	got := parallel(t, 2*maxRegistrationsPerIP, e.url+registerPath, "application/json", registerBody, sameIP)
	if got[201] != maxRegistrationsPerIP || got[429] != maxRegistrationsPerIP {
		t.Fatalf("answers %v", got)
	}
	if n := rows(t, e, ClientsCollectionId, dbx.HashExp{"dynamic": true}); n != maxRegistrationsPerIP {
		t.Fatalf("%d clients, want %d", n, maxRegistrationsPerIP)
	}
	uris := `"https://example.com/` + strings.Repeat("a", maxRedirectURIsLen) + `"`
	got = parallel(t, 1, e.url+registerPath, "application/json",
		func(int) string { return `{"client_name":"x","redirect_uris":[` + uris + `]}` }, func(int) string { return "203.0.113.9" })
	if got[400] != 1 {
		t.Fatalf("long redirect URIs: %v", got)
	}
}

// Registrations never fail for being too many overall: the oldest client nobody approved makes room, and approved
// clients and the ones an admin added stay.
func TestUnusedClientsMakeRoom(t *testing.T) {
	e := newEnv(t, Config{DynamicRegistration: true})
	trustIPHeader(t, e)
	e.srv.maxUnused = 20
	added, _, err := e.srv.AddClient("Mine", []string{"http://127.0.0.1/cb"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	approved, _, err := e.srv.AddClient("Approved", []string{"http://127.0.0.1/cb"}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	_, challenge := pkce()
	b := newBrowser(t)
	b.get(e.url + authorizePath + "?" + url.Values{"client_id": {approved.Id}, "redirect_uri": {"http://127.0.0.1/cb"},
		"response_type": {"code"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {"s"}}.Encode())
	b.submit("password", map[string]string{"collection": core.CollectionNameSuperusers, "email": "test@example.com", "password": "1234567890"})
	if res := b.submit("allow", nil); !strings.Contains(res.Header.Get("Location"), "code=") {
		t.Fatalf("approve: %d %s", b.status, b.page)
	}

	got := parallel(t, 60, e.url+registerPath, "application/json", registerBody, func(i int) string { return fmt.Sprintf("198.51.100.%d", i+1) })
	if got[201] != 60 {
		t.Fatalf("answers %v", got)
	}
	if n := rows(t, e, ClientsCollectionId, dbx.HashExp{"unused": true}); n != 20 {
		t.Fatalf("%d unused clients kept, want 20", n)
	}
	for _, c := range []*Client{added, approved} {
		if _, err := e.srv.FindClient(c.Id); err != nil {
			t.Fatalf("%s was removed", c.Name)
		}
	}
}

func TestClientIP(t *testing.T) {
	e := newEnv(t, Config{})
	for remote, want := range map[string]string{
		"203.0.113.7:99": "203.0.113.7", "[::ffff:203.0.113.7]:99": "203.0.113.7", "[2001:db8:1:2:3::4]:99": "2001:db8:1:2::/64",
	} {
		re := &core.RequestEvent{App: e.app}
		re.Request = httptest.NewRequest(http.MethodPost, devicePath, nil)
		re.Request.RemoteAddr = remote
		if got := clientIP(re); got != want {
			t.Errorf("%s: %q, want %q", remote, got, want)
		}
	}
}

func postForm(t *testing.T, target string, form url.Values) (int, map[string]any) {
	t.Helper()
	res, err := (&http.Client{Transport: &http.Transport{}}).PostForm(target, form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}
