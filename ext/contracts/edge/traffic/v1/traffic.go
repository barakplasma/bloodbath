// Package trafficv1 is the edge.traffic/v1 contract: the requests a fleet's edges serve. Each edge reports its counts
// all the time and, while someone is watching, a sample of its requests every second. Whoever has the scope reads the
// edges and follows their counts and samples as they arrive.
//
// A wire contract at /api/_c/edge.traffic/v1. Whatever manages the fleet provides it. Edges call it.
//
// What a provider keeps to:
//
//   - A request is counted once, at the edge it entered. The edge it was forwarded to doesn't count it.
//   - The provider keeps each edge's last Counts. It stores no Sample: it passes one on to whoever is watching.
//   - An edge sends samples only while someone watches. The answer to each report and each sample says whether to.
//   - A slow watcher misses samples. It never holds up an edge or another watcher.
package trafficv1

//go:generate go run pocketone.dev/ext/contracts/cmd/contractgen

import (
	"context"
	"time"

	"pocketone.dev/ext/contracts/types/edge/v1"
	"pocketone.dev/ext/extkit"
)

// Traffic is the requests a fleet's edges serve.
//
//contract:id edge.traffic/v1
//contract:title Fleet traffic
//contract:allows Report the requests the fleet's servers answer
//contract:allows:read See the fleet's servers and the requests they answer: hostnames, and visitors' IP addresses and countries
type Traffic interface {
	// Report replaces an edge's counts with those of its latest window.
	//
	//op: POST report nocommand
	Report(ctx context.Context, a extkit.Auth, in Counts) (Result, error)

	// Sample passes one edge's sampled requests on to whoever is watching.
	//
	//op: POST sample nocommand
	Sample(ctx context.Context, a extkit.Auth, in Sample) (Result, error)

	// Edges lists the fleet's edges, sorted by name.
	//
	//op: GET edges nocommand
	Edges(ctx context.Context, a extkit.Auth) (EdgeList, error)

	// Stream follows the fleet's traffic: every edge's latest counts first, then counts and samples as edges send them
	// (its entries are Events). The fleet is watched while at least one stream is open.
	//
	//op: GET stream nocommand
	Stream(ctx context.Context, a extkit.Auth) (extkit.Stream, error)
}

// Result answers an edge: whether anyone is watching. Yes: it sends a Sample every SampleEvery. No: it sends none.
type Result struct {
	Watched bool `json:"watched"`
}

// EdgeList is every edge of the fleet.
type EdgeList struct {
	Edges []edgetypesv1.Edge `json:"edges"`
	At    time.Time          `json:"at"` // now, by the provider's clock: an edge's LastSeen is by it too
}

const (
	// SampleEvery is how often an edge sends a sample while the fleet is watched.
	SampleEvery = time.Second
	// MaxRequests is the most requests one sample holds. Half are kept for errors (status 500 and up), so a few
	// failures show among many successes.
	MaxRequests = 40
	// MaxTop is the most entries in each of Counts' lists.
	MaxTop = 10
	// ReportEvery is how often an edge reports its counts, so also the longest a watcher waits for the first samples.
	ReportEvery = 10 * time.Second
	// PingEvery is how often an idle stream gets a ping, so a dead one shows.
	PingEvery = 25 * time.Second
)

// Counts is what entered one edge in a window of time.
type Counts struct {
	Edge     string    `json:"edge"` // the edge id, such as lax-1
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
	Requests int       `json:"requests"`
	Errors   int       `json:"errors"` // answered with status 500 and up, whether by the host or by an app it runs
	// The most frequent of each, most first, up to MaxTop.
	Hosts     []Count `json:"hosts,omitempty"`     // hostnames
	IPs       []Count `json:"ips,omitempty"`       // visitors' addresses
	Countries []Count `json:"countries,omitempty"` // ISO 3166-1 alpha-2; empty when the edge can't tell
}

// Count is how many requests had one value.
type Count struct {
	Value    string `json:"value"`
	Requests int    `json:"requests"`
}

// Sample is what entered one edge since its last sample: how many requests, where they were served, and some of them.
type Sample struct {
	Edge     string         `json:"edge"` // the edge id, such as lax-1
	Since    time.Time      `json:"since"`
	Until    time.Time      `json:"until"`
	Total    int            `json:"total"`              // all that entered, sampled or not
	ServedBy map[string]int `json:"served_by"`          // Total by the edge that served them (this one included)
	Requests []Request      `json:"requests,omitempty"` // up to MaxRequests, picked at random
}

// Request is one request that entered at the sample's edge. It says nothing about the visitor or the app.
type Request struct {
	At        time.Time `json:"at"`        // when it was answered
	ServedBy  string    `json:"served_by"` // the edge that served it
	Status    int       `json:"status"`
	MS        int64     `json:"ms"`                   // from entering to answered
	ForwardMS int64     `json:"forward_ms,omitempty"` // of MS, waiting for the edge that served it
}

// Event kinds, in Event.Kind.
const (
	KindHello  = "hello"  // the first event: Edges, every edge's latest counts
	KindCounts = "counts" // an edge reported: Counts
	KindSample = "sample" // an edge sent a sample: Sample
	KindPing   = "ping"   // nothing happened for PingEvery
)

// Event is one entry on the stream.
type Event struct {
	Kind   string   `json:"kind"`
	Edges  []Counts `json:"edges,omitempty"`  // hello
	Counts *Counts  `json:"counts,omitempty"` // counts
	Sample *Sample  `json:"sample,omitempty"` // sample
}

// ErrInvalid: a report or sample names no edge, or holds more than the contract allows.
var ErrInvalid = &extkit.Error{Code: "invalid", Message: "invalid traffic report", Status: 400}

// ErrUnknownEdge: the fleet has no edge with that name.
var ErrUnknownEdge = &extkit.Error{Code: "unknown_edge", Message: "no edge has that name", Status: 404}
