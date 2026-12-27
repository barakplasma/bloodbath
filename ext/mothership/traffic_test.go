package mothership_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/mothership"
)

// trafficApp is a mothership with one edge, lax-1.
func trafficApp(t *testing.T) trafficv1.Traffic {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if _, err := extkit.Setup(app, []extkit.Extension{&mothership.Schema{Enabled: new(true)}, &mothership.Server{Enabled: new(true)}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := mothership.EnsureCollections(app); err != nil {
		t.Fatal(err)
	}
	col, err := app.FindCollectionByNameOrId("edges")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Load(map[string]any{"edge_id": "lax-1", "region": "lax", "status": "online"})
	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}
	return trafficv1.Contract.Must(app)
}

// watch opens a stream and hands over its events. stop closes it, as the route does when a watcher leaves.
func watch(t *testing.T, tr trafficv1.Traffic) (events <-chan trafficv1.Event, stop func()) {
	t.Helper()
	st, err := tr.Stream(t.Context(), extkit.Internal)
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan trafficv1.Event, 64)
	for _, e := range st.Initial {
		ch <- e.(trafficv1.Event)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = st.Run(ctx, func(e any) error { ch <- e.(trafficv1.Event); return nil })
	}()
	return ch, func() { cancel(); <-done; st.Close() }
}

func next(t *testing.T, ch <-chan trafficv1.Event) trafficv1.Event {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
		return trafficv1.Event{}
	}
}

func TestTraffic(t *testing.T) {
	tr := trafficApp(t)
	ctx, a := t.Context(), extkit.Internal

	list, err := tr.Edges(ctx, a)
	if err != nil || len(list.Edges) != 1 || list.Edges[0].Name != "lax-1" || list.Edges[0].Region != "lax" || time.Since(list.At) > time.Minute {
		t.Fatalf("edges: %+v %v", list, err)
	}
	if _, err := tr.Report(ctx, a, trafficv1.Counts{Edge: "nope-1"}); !errors.Is(err, trafficv1.ErrUnknownEdge) {
		t.Fatalf("a stranger's report: %v", err)
	}
	if _, err := tr.Sample(ctx, a, trafficv1.Sample{Edge: "nope-1"}); !errors.Is(err, trafficv1.ErrUnknownEdge) {
		t.Fatalf("a stranger's sample: %v", err)
	}
	if _, err := tr.Report(ctx, a, trafficv1.Counts{Edge: "lax-1", Hosts: make([]trafficv1.Count, trafficv1.MaxTop+1)}); !errors.Is(err, trafficv1.ErrInvalid) {
		t.Fatalf("too many hosts: %v", err)
	}
	report := func(n int, watched bool) {
		t.Helper()
		if res, err := tr.Report(ctx, a, trafficv1.Counts{Edge: "lax-1", Requests: n}); err != nil || res.Watched != watched {
			t.Fatalf("report %d: %+v %v, want watched %v", n, res, err, watched)
		}
	}
	report(3, false)
	report(5, false)

	w1, stop1 := watch(t, tr)
	w2, stop2 := watch(t, tr)
	for _, w := range []<-chan trafficv1.Event{w1, w2} {
		if e := next(t, w); e.Kind != trafficv1.KindHello || len(e.Edges) != 1 || e.Edges[0].Requests != 5 {
			t.Fatalf("hello: %+v", e)
		}
	}
	if res, err := tr.Sample(ctx, a, trafficv1.Sample{Edge: "lax-1", Total: 9}); err != nil || !res.Watched {
		t.Fatalf("sample: %+v %v", res, err)
	}
	report(7, true)
	for _, w := range []<-chan trafficv1.Event{w1, w2} {
		if e := next(t, w); e.Kind != trafficv1.KindSample || e.Sample.Total != 9 {
			t.Fatalf("sample: %+v", e)
		}
		if e := next(t, w); e.Kind != trafficv1.KindCounts || e.Counts.Requests != 7 {
			t.Fatalf("counts: %+v", e)
		}
	}
	stop1()
	report(8, true)
	stop2()
	report(9, false)
}

// A watcher that doesn't read misses events; it never holds up an edge.
func TestTrafficSlowWatcher(t *testing.T) {
	tr := trafficApp(t)
	st, err := tr.Stream(t.Context(), extkit.Internal)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	done := make(chan error, 1)
	go func() {
		for range 1000 {
			if _, err := tr.Sample(t.Context(), extkit.Internal, trafficv1.Sample{Edge: "lax-1"}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a watcher that doesn't read held up the edge")
	}
}
