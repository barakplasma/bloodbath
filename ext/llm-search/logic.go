package llmsearch

import (
	_ "embed"
	"strings"

	"pocketone.dev/ext/extkit/blood"
)

//go:generate go run pocketone.dev/ext/extkit/blood/build blood/search

//go:embed blood/search/llm_search.wasm
var searchWasm []byte

// logic is what search decides, in blood/search. Go keeps what touches the app: the database, files, the network,
// goroutines and hooks. The types here have the JSON names of the Blood ones.
var logic = blood.New("llm-search", searchWasm)

// Which files are read, and what they're called: blood/search/files.blood.
var (
	keepNames = blood.Func[listing, []bool](logic, "keep")
	unzip     = blood.Func[[]string, []string](logic, "unzip") // "" for an entry to leave out
	cleanPath = blood.Func[string, string](logic, "folder")
	pageURL   = blood.Func[published, string](logic, "page_url")
)

type listing struct {
	Names   []string `json:"names"` // one that ends in "/" is a folder
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type published struct {
	Pattern string `json:"pattern"`
	File    string `json:"file"`
}

// Documents, and the text of the ones made from something else: blood/search/documents.blood.
var (
	admit      = blood.Func[arrival, admitted](logic, "admit")
	pageText   = blood.Func[page, pageDoc](logic, "page")
	commitText = blood.Func[commit, string](logic, "commit")
	recordText = blood.Func[[]fieldValue, string](logic, "record")
)

type arrival struct {
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	Replaces     *int64 `json:"replaces"` // the size of the version it replaces
	Documents    int    `json:"documents"`
	Bytes        int64  `json:"bytes"`
	MaxDocuments int    `json:"max_documents"`
	MaxBytes     int64  `json:"max_bytes"`
}

type admitted struct {
	Kind string `json:"kind"`
	File string `json:"file"`
}

type page struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
	Body        string `json:"body"`
}

type pageDoc struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
}

type commit struct {
	Hash    string   `json:"hash"`
	Author  string   `json:"author"`
	Date    string   `json:"date"`
	Message string   `json:"message"`
	Files   []string `json:"files"`
}

type fieldValue struct {
	Text string `json:"text"`
	HTML bool   `json:"html"`
}

// Reading sources and embedding: blood/search/sources.blood.
var (
	interval = blood.Func[string, int64](logic, "every") // seconds, 0 for never
	outcome  = blood.Func[readResult, readOutcome](logic, "outcome")
	batches  = blood.Func[round, roundPlan](logic, "batch")
)

type readResult struct {
	Kind   string   `json:"kind"`
	Every  string   `json:"every"`
	Error  string   `json:"error"`
	Failed []string `json:"failed"`
	Of     int      `json:"of"`
}

type readOutcome struct {
	Status    string `json:"status"`
	Error     string `json:"error"`
	KeepState bool   `json:"keep_state"`
	Next      int64  `json:"next"` // seconds, 0 for never
}

type round struct {
	Chunks     []waiting `json:"chunks"`
	Have       []string  `json:"have"` // hashes with a vector already
	Requests   int       `json:"requests"`
	PerRequest int       `json:"per_request"`
	Chars      int       `json:"chars"`
}

type waiting struct {
	Hash  string `json:"hash"`
	Chars int    `json:"chars"`
}

type roundPlan struct {
	Requests [][]int `json:"requests"` // each request's chunks
	From     []int   `json:"from"`     // the request each chunk's vector comes from, -1 for one there is already
}

// Ranking: blood/search/rank.blood.
var (
	ftsQuery = blood.Func[string, string](logic, "terms")
	fuse     = blood.Func[rankings, []fused](logic, "fuse")
)

type rankings struct {
	Keyword []string `json:"keyword"`
	Meaning []string `json:"meaning"`
}

type fused struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

// validText makes text from outside safe to give a component: a file's name or a commit's author can be any bytes.
func validText(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }
