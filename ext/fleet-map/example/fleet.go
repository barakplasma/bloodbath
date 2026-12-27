package main

import (
	"context"
	"math/rand/v2"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	trafficv1 "pocketone.dev/ext/contracts/edge/traffic/v1"
	edgetypesv1 "pocketone.dev/ext/contracts/types/edge/v1"
	"pocketone.dev/ext/extkit"
)

// madeUpFleet provides edge.traffic/v1 with numbers it makes up, in place of a mothership.
type madeUpFleet struct{}

func (*madeUpFleet) Name() string { return "made-up-fleet" }

func (*madeUpFleet) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("edge.traffic/v1")}
}

func (*madeUpFleet) Register(app core.App, _ extkit.Config) error {
	trafficv1.Contract.Provide(app, traffic{})
	return nil
}

var fleet = []edgetypesv1.Edge{
	{Name: "ams-1", Region: "ams", Status: "online"},
	{Name: "lax-1", Region: "lax", Status: "online"},
	{Name: "new-1", Region: "new", Status: "online"}, // the map doesn't know this region
	{Name: "sao-1", Region: "sao", Status: "draining"},
	{Name: "sgp-1", Region: "sgp", Status: "online"},
	{Name: "syd-1", Region: "syd", Status: "offline"},
}

// traffic has no Report or Sample: nothing reports here.
type traffic struct{ trafficv1.Traffic }

func (traffic) Edges(context.Context, extkit.Auth) (trafficv1.EdgeList, error) {
	out := trafficv1.EdgeList{At: time.Now().UTC()}
	for _, e := range fleet {
		e.LastSeen = out.At.Add(-4 * time.Second)
		if e.Status == "offline" {
			e.LastSeen = out.At.Add(-3 * time.Hour)
		}
		out.Edges = append(out.Edges, e)
	}
	return out, nil
}

// Stream sends every online edge's sample each second and its counts every five.
func (traffic) Stream(context.Context, extkit.Auth) (extkit.Stream, error) {
	return extkit.Stream{Run: func(ctx context.Context, send func(any) error) error {
		if err := send(trafficv1.Event{Kind: trafficv1.KindHello}); err != nil {
			return nil
		}
		tick := time.NewTicker(trafficv1.SampleEvery)
		defer tick.Stop()
		for n := 0; ; n++ {
			for _, e := range fleet {
				if e.Status != "online" {
					continue
				}
				if err := send(trafficv1.Event{Kind: trafficv1.KindSample, Sample: sample(e.Name)}); err != nil {
					return nil
				}
				if n%5 == 0 {
					if err := send(trafficv1.Event{Kind: trafficv1.KindCounts, Counts: counts(e.Name)}); err != nil {
						return nil
					}
				}
			}
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
			}
		}
	}}, nil
}

func sample(edge string) *trafficv1.Sample {
	now := time.Now().UTC()
	s := &trafficv1.Sample{Edge: edge, Since: now.Add(-time.Second), Until: now, ServedBy: map[string]int{}}
	for range 3 + rand.IntN(10) {
		r := trafficv1.Request{At: now, ServedBy: edge, Status: []int{200, 200, 200, 200, 200, 304, 404, 500}[rand.IntN(8)], MS: 20}
		if rand.IntN(3) > 0 {
			r.ServedBy = []string{"ams-1", "lax-1", "sgp-1"}[rand.IntN(3)]
		}
		s.ServedBy[r.ServedBy]++
		s.Requests = append(s.Requests, r)
	}
	s.Total = len(s.Requests)
	return s
}

func counts(edge string) *trafficv1.Counts {
	now, n := time.Now().UTC(), 20+rand.IntN(60)
	return &trafficv1.Counts{Edge: edge, Since: now.Add(-5 * time.Second), Until: now, Requests: n, Errors: rand.IntN(n / 4),
		Hosts:     []trafficv1.Count{{Value: "shop.example.com", Requests: n / 2}, {Value: "blog.example.com", Requests: n / 4}},
		IPs:       []trafficv1.Count{{Value: "203.0.113.7", Requests: n / 3}, {Value: "2001:db8::7", Requests: n / 5}},
		Countries: []trafficv1.Count{{Value: "US", Requests: n / 2}, {Value: "JP", Requests: n / 4}, {Value: "BR", Requests: n / 8}}}
}
