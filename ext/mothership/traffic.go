package mothership

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	resolvev1 "pocketone.dev/ext/contracts/instance/resolve/v1"
	edgetypesv1 "pocketone.dev/ext/contracts/types/edge/v1"
	"pocketone.dev/ext/extkit"
)

// watcherQueue is how many events wait for a slow watcher before it misses some.
const watcherQueue = 256

// traffic provides edge.traffic/v1: each edge's last counts, in memory, and samples passed on to open streams.
type traffic struct {
	app  core.App
	stop <-chan struct{} // closed at shutdown: ends every stream

	mu       sync.Mutex
	counts   map[string]trafficv1.Counts // by edge
	watchers map[chan trafficv1.Event]struct{}
}

var _ trafficv1.Traffic = (*traffic)(nil)

func newTraffic(app core.App, stop <-chan struct{}) *traffic {
	return &traffic{app: app, stop: stop, counts: map[string]trafficv1.Counts{}, watchers: map[chan trafficv1.Event]struct{}{}}
}

// Edges implements [trafficv1.Traffic], with the edges instance.resolve/v1 lists.
func (t *traffic) Edges(ctx context.Context, _ extkit.Auth) (trafficv1.EdgeList, error) {
	list, err := resolvev1.Contract.Must(t.app).Edges(ctx)
	if err != nil {
		return trafficv1.EdgeList{}, err
	}
	out := trafficv1.EdgeList{Edges: append([]edgetypesv1.Edge{}, list.Edges...), At: time.Now().UTC()}
	sort.Slice(out.Edges, func(i, j int) bool { return out.Edges[i].Name < out.Edges[j].Name })
	return out, nil
}

// member checks that the fleet has an edge called name, the first time it reports.
func (t *traffic) member(ctx context.Context, name string) error {
	t.mu.Lock()
	_, known := t.counts[name]
	t.mu.Unlock()
	if known {
		return nil
	}
	list, err := t.Edges(ctx, extkit.Internal)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list.Edges, func(e edgetypesv1.Edge) bool { return e.Name == name }) {
		return trafficv1.ErrUnknownEdge
	}
	return nil
}

// Report implements [trafficv1.Traffic].
func (t *traffic) Report(ctx context.Context, _ extkit.Auth, in trafficv1.Counts) (trafficv1.Result, error) {
	if in.Edge == "" || max(len(in.Hosts), len(in.IPs), len(in.Countries)) > trafficv1.MaxTop || in.Requests < 0 || in.Errors < 0 {
		return trafficv1.Result{}, trafficv1.ErrInvalid
	}
	if err := t.member(ctx, in.Edge); err != nil {
		return trafficv1.Result{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.counts[in.Edge] = in
	return t.sendLocked(trafficv1.Event{Kind: trafficv1.KindCounts, Counts: &in}), nil
}

// Sample implements [trafficv1.Traffic].
func (t *traffic) Sample(ctx context.Context, _ extkit.Auth, in trafficv1.Sample) (trafficv1.Result, error) {
	if in.Edge == "" || len(in.Requests) > trafficv1.MaxRequests || in.Total < 0 {
		return trafficv1.Result{}, trafficv1.ErrInvalid
	}
	if err := t.member(ctx, in.Edge); err != nil {
		return trafficv1.Result{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sendLocked(trafficv1.Event{Kind: trafficv1.KindSample, Sample: &in}), nil
}

// sendLocked queues ev for every watcher; one whose queue is full misses it. It says whether there are any.
func (t *traffic) sendLocked(ev trafficv1.Event) trafficv1.Result {
	for ch := range t.watchers {
		select {
		case ch <- ev:
		default:
		}
	}
	return trafficv1.Result{Watched: len(t.watchers) > 0}
}

// Stream implements [trafficv1.Traffic].
func (t *traffic) Stream(context.Context, extkit.Auth) (extkit.Stream, error) {
	ch := make(chan trafficv1.Event, watcherQueue)
	hello := trafficv1.Event{Kind: trafficv1.KindHello}
	t.mu.Lock()
	t.watchers[ch] = struct{}{}
	for _, c := range t.counts {
		hello.Edges = append(hello.Edges, c)
	}
	t.mu.Unlock()
	sort.Slice(hello.Edges, func(i, j int) bool { return hello.Edges[i].Edge < hello.Edges[j].Edge })
	return extkit.Stream{
		Initial: []any{hello},
		Run: func(ctx context.Context, send func(any) error) error {
			ping := time.NewTicker(trafficv1.PingEvery)
			defer ping.Stop()
			for {
				ev := trafficv1.Event{Kind: trafficv1.KindPing}
				select {
				case <-ctx.Done():
					return nil
				case <-t.stop:
					return nil
				case ev = <-ch:
					ping.Reset(trafficv1.PingEvery)
				case <-ping.C:
				}
				if send(ev) != nil {
					return nil // the watcher went away
				}
			}
		},
		Close: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			delete(t.watchers, ch)
		},
	}, nil
}
