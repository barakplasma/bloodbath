package fleetmap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	edgetypesv1 "pocketone.dev/ext/contracts/types/edge/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/conformance"
	fleetmap "pocketone.dev/ext/fleet-map"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/superdash/superdashtest"
)

// fakeFleet has one edge and a stream that ends after its hello.
type fakeFleet struct{}

func (fakeFleet) Name() string { return "fake-fleet" }
func (fakeFleet) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("edge.traffic/v1")}
}
func (fakeFleet) Register(app core.App, _ extkit.Config) error {
	trafficv1.Contract.Provide(app, fakeTraffic{})
	return nil
}

type fakeTraffic struct{ trafficv1.Traffic }

func (fakeTraffic) Edges(context.Context, extkit.Auth) (trafficv1.EdgeList, error) {
	return trafficv1.EdgeList{Edges: []edgetypesv1.Edge{{Name: "lax-1", Status: "online"}}}, nil
}

func (fakeTraffic) Stream(context.Context, extkit.Auth) (extkit.Stream, error) {
	return extkit.Stream{Initial: []any{trafficv1.Event{Kind: trafficv1.KindHello, Edges: []trafficv1.Counts{{Edge: "lax-1", Requests: 7}}}}}, nil
}

func TestConformance(t *testing.T) {
	conformance.Run(t, func() extkit.Extension { return fleetmap.New() },
		conformance.Options{Deps: []extkit.Extension{kv.New(), fakeFleet{}}})
}

func TestPage(t *testing.T) {
	s := superdashtest.New(t, nil, fakeFleet{}, fleetmap.New())
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)

	page := s.Page("/_/fleet-map/", super, 200, []string{"data-fleet", `data-status="draining"`}, []string{` style="`, "<script>"})
	files := regexp.MustCompile(`(?:href|src)="(/_/(?:fleet-map|collections)/[^"]+\.(?:js|css))"`).FindAllStringSubmatch(page, -1)
	if len(files) != 5 {
		t.Errorf("files: %v", files)
	}
	for _, f := range files {
		if res := s.Do("GET", f[1], nil, super); res.StatusCode != 200 {
			t.Errorf("%s: %d", f[1], res.StatusCode)
		}
	}
	if p := s.Do("GET", "/_/fleet-map/", nil, super).Header.Get("Content-Security-Policy"); !strings.Contains(p, "https://tile.openstreetmap.org") {
		t.Errorf("no map pictures: %s", p)
	}
	s.Page("/_/fleet-map/", user, 404, nil, []string{"data-fleet"})
	s.Page("/_/", super, 200, []string{`href="/_/fleet-map/"`}, nil)
	s.Page("/_/", user, 200, nil, []string{"fleet-map"})
}

// The page's script calls the contract with the token, as the dashboard's cookie isn't enough.
func TestToken(t *testing.T) {
	s := superdashtest.New(t, nil, fakeFleet{}, fleetmap.New())
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)

	res := s.Do("POST", "/_/fleet-map/token", nil, super)
	var got struct{ Token string }
	if err := json.Unmarshal([]byte(s.Body(res)), &got); err != nil || res.StatusCode != 200 || got.Token == "" {
		t.Fatalf("status %d, %v", res.StatusCode, err)
	}
	if c := res.Header.Get("Cache-Control"); !strings.Contains(c, "no-store") {
		t.Errorf("Cache-Control: %s", c)
	}
	get := func(path string, as func(*http.Request)) (int, string) {
		req, w := httptest.NewRequest("GET", path, nil), httptest.NewRecorder()
		as(req)
		s.Handler.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	token := func(r *http.Request) { r.Header.Set("Authorization", got.Token) }
	for path, has := range map[string]string{
		"/api/_c/edge.traffic/v1/edges":  `"name":"lax-1"`,
		"/api/_c/edge.traffic/v1/stream": `data: {"kind":"hello","edges":[{"edge":"lax-1"`,
	} {
		if code, body := get(path, token); code != 200 || !strings.Contains(body, has) {
			t.Errorf("%s with the token: %d %s", path, code, body)
		}
		if code, _ := get(path, super); code == 200 {
			t.Errorf("%s: the cookie is enough", path)
		}
	}

	foreign := func(r *http.Request) {
		super(r)
		r.Header.Set("Origin", "https://example.org")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}
	for name, as := range map[string]func(*http.Request){"a user": user, "signed out": nil, "another site": foreign} {
		if res := s.Do("POST", "/_/fleet-map/token", nil, as); res.StatusCode < 300 || strings.Contains(s.Body(res), `"token"`) {
			t.Errorf("%s: status %d", name, res.StatusCode)
		}
	}
}
