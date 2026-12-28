package llmsearch

import (
	"context"
	"errors"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"testing"

	searchv1 "pocketone.dev/ext/contracts/llm/search/v1"
	"pocketone.dev/ext/extkit/blood"
	"pocketone.dev/ext/extkit/blood/bloodtest"
)

// The app limits, splits and reads pages in Go (documents.go, chunk.go, fetch.go). The component can too.
var (
	admit    = blood.Func[arrival, admitted](logic, "admit")
	pageText = blood.TextFunc[page, string](logic, "page") // gives the kind and the text
	splitDoc = blood.TextFunc[chunkInput, []chunkAt](logic, "split")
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
}

type chunkInput struct {
	Markdown bool `json:"markdown"`
	Target   int  `json:"target"`
	Max      int  `json:"max"`
}

type chunkAt struct {
	Heading string `json:"heading"`
	Anchor  string `json:"anchor"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	At      int    `json:"at"` // where its text is in what the chunker wrote
	Len     int    `json:"len"`
}

func bloodSplit(t testing.TB, kind, text string) []piece {
	t.Helper()
	at, all, err := splitDoc(t.Context(), chunkInput{Markdown: kind == KindMarkdown, Target: ChunkTarget, Max: ChunkMax}, text)
	if err != nil {
		t.Fatal(err)
	}
	pieces := make([]piece, len(at))
	for i, p := range at {
		pieces[i] = piece{Heading: p.Heading, Anchor: p.Anchor, Start: p.Start, End: p.End, Text: all[p.At : p.At+p.Len]}
	}
	return pieces
}

func TestLogicIsBuilt(t *testing.T) { bloodtest.Fresh(t, searchWasm, "blood/search") }

func call[I, O any](t *testing.T, f func(context.Context, I) (O, error), in I) O {
	t.Helper()
	out, err := f(t.Context(), in)
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	return out
}

// words joins up to n random pieces.
func words(r *rand.Rand, n int, pieces ...string) string {
	var b strings.Builder
	for range r.IntN(n + 1) {
		b.WriteString(pieces[r.IntN(len(pieces))])
	}
	return b.String()
}

// The Blood logic answers as the Go it replaced (for HTML, with that one's bugs fixed), on random input made of the pieces that matter to each.
func TestLogicAsGo(t *testing.T) {
	const runs = 20000
	same := func(t *testing.T, in, got, want any) {
		t.Helper()
		if got != want {
			t.Fatalf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
	t.Run("html", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(1, 1))
		for range runs {
			s := words(r, 14, "<p>", "</p>", "<h2 class='a>b'>", "</h2>", "<li>", "<ul>", "<pre>", "</pre>", "<br/>", "<br />", "<td>", "<title>",
				"</title>", "<TITLE>", "</Title >", "<nav>", "</nav>", "<svg/>", "<a href=x/>", "<script>", "</script>", "<style>", "</style",
				"<textarea>", "</textarea>", "<!-- a > b -->", "<!-->", "<!--->", "<!--", "-->", "--!>", "<!doctype html>", "<?xml?>", "</>",
				"</ x>", "<", ">", "/", "=", "\"", "'", " ", "\n", "\r\n", "\r", "é", "\u00a0", "text", "a b", "&amp;", "&lt;p&gt;", "&nbsp;",
				"&#8217;", "&copy", "&notit;", "&bogus;", "&", "<div", "<x y=1 y=\"2\"/>", "<plaintext>", "<table", "<button/>", "<iframe/>", "<b>", "</b>", "<hr>")
			if _, in, ok := strings.Cut(s, "<script>"); ok && strings.Contains(in, "<!--") && strings.Contains(in, "<script>") {
				continue // raw_end's shortcut
			}
			same(t, s, pageOf(t, s), goHTML(s))
		}
	})
	t.Run("files", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(2, 2))
		pats := func() []string {
			out := make([]string, r.IntN(3))
			for i := range out {
				out[i] = words(r, 5, "a", "b", "é", "/", "*", "?", "[", "]", "[a-c]", "[^a]", "-", "^", `\`, "*.md", "docs", ".")
			}
			return out
		}
		for range runs / 20 {
			in := listing{Include: pats(), Exclude: pats()}
			for range 20 {
				in.Names = append(in.Names, words(r, 6, "a", "b", "c", "é", "/", "/", `\`, ".", ".md", "docs", "node_modules", "go.sum", "-", "]"))
			}
			keep := call(t, keepNames, in)
			for i, n := range in.Names {
				if strings.HasSuffix(n, "/") || strings.HasSuffix(n, `\`) {
					continue // a folder, which Go had no question for
				}
				if want := !goSkipPath(n, in.Exclude) && goIncluded(n, in.Include); keep[i] != want {
					t.Fatalf("%q include %q exclude %q: %v, want %v", n, in.Include, in.Exclude, keep[i], want)
				}
			}
		}
	})
	t.Run("names", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(3, 3))
		for range runs {
			n := words(r, 5, "a", "b.md", ".MDX", ".go", "index", "/", "/index.md", "İ.É", `\`, strings.Repeat("x", 60))
			a := call(t, admit, arrival{Name: n})
			same(t, n, a.Kind, kindOf(n))
			// a name that is empty or ends in a slash, which no document has, got Go's "." or its folder's name
			if n != "" && !strings.HasSuffix(strings.ReplaceAll(n, `\`, "/"), "/") {
				same(t, n, a.File, sourceName(n))
			}
			for _, p := range []string{"", "/{path}", "/docs/{path}", "https://x.y/{path}.html", "/d?p={path}"} {
				same(t, n, call(t, pageURL, published{p, n}), goPageURL(p, n))
			}
		}
	})
	t.Run("zip", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(4, 4))
		for range runs {
			names := make([]string, r.IntN(4))
			var files []string
			for i := range names {
				names[i] = words(r, 1, "top/", "top/", "top/", "x", "__MACOSX/") + words(r, 3, "a", "/", "b.md", ".git", "é")
				if !strings.HasSuffix(names[i], "/") && !strings.HasPrefix(names[i], "__MACOSX/") {
					files = append(files, names[i])
				}
			}
			top := goCommonTop(files)
			for i, got := range call(t, unzip, names) {
				want := ""
				if p := strings.TrimPrefix(names[i], top); slices.Contains(files, names[i]) && !goSkipPath(p, nil) {
					want = p
				}
				same(t, names, got, want)
			}
		}
	})
	t.Run("folder", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(5, 5))
		for range runs {
			p := words(r, 7, "a", "b", ".", "..", "/", "/", `\`, " ")
			got, err := cleanPath(t.Context(), p)
			q := strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
			want := path.Clean(q)
			if bad := q == "" || path.IsAbs(q) || want == ".." || strings.HasPrefix(want, "../"); bad != (err != nil) {
				t.Fatalf("%q: %v", p, err)
			} else if !bad {
				same(t, p, got, want)
			}
		}
	})
	t.Run("text", func(t *testing.T) {
		t.Parallel()
		r := rand.New(rand.NewPCG(6, 6))
		pieces := []string{"a", "Word", "é", "_", "9", "½", "Ⅷ", "中文", " ", "\n", "\t", "\u00a0", "\"", "-", "<p>", "</DIV>", "<b>", "</b>", "<preface x>",
			"&amp;", "&lt;", ">", ".", "*"}
		for range runs {
			s := words(r, 12, pieces...)
			same(t, s, call(t, ftsQuery, s), goTerms(s))
			c := commit{Hash: "abc", Author: "Ada", Date: "2026-01-02", Message: s, Files: make([]string, max(0, r.IntN(60)))}
			same(t, s, call(t, commitText, c), goCommit(c))
			values := []fieldValue{{s, r.IntN(2) == 0}, {words(r, 5, pieces...), r.IntN(2) == 0}}
			same(t, values, call(t, recordText, values), goRecord(values))
		}
	})
}

// pageOf is a page's text.
func pageOf(t testing.TB, html string) string {
	t.Helper()
	kind, text, err := pageText(t.Context(), page{ContentType: "text/html"}, html)
	if err != nil || kind != KindMarkdown {
		t.Fatal(kind, err)
	}
	return text
}

// The pages that come with Go.
func TestHTMLPagesAsGo(t *testing.T) {
	for name, body := range webPages(t) {
		if got, want := pageOf(t, body), goHTML(body); got != want {
			t.Errorf("%s differs", name)
		}
	}
}

func TestAdmit(t *testing.T) {
	old := int64(100)
	for _, c := range []struct {
		in arrival
		ok bool
	}{
		{arrival{Documents: 1, MaxDocuments: 2}, true},
		{arrival{Documents: 2, MaxDocuments: 2}, false},
		{arrival{Documents: 2, MaxDocuments: 2, Replaces: &old}, true}, // counted once
		{arrival{Bytes: 100, Size: 50, MaxBytes: 150}, true},
		{arrival{Bytes: 100, Size: 51, MaxBytes: 150}, false},
		{arrival{Bytes: 100, Size: 150, MaxBytes: 150, Replaces: &old}, true},
	} {
		_, err := admit(t.Context(), c.in)
		if c.ok && err != nil || !c.ok && !errors.Is(err, searchv1.ErrTooLarge) {
			t.Errorf("%+v: %v", c.in, err)
		}
	}
}

func TestOutcome(t *testing.T) {
	for _, c := range []struct {
		in   readResult
		want readOutcome
	}{
		{readResult{Kind: "git", Every: "day"}, readOutcome{SourceReady, "", true, 24 * 3600}},
		{readResult{Kind: "dir"}, readOutcome{SourceReady, "", true, 300}},
		{readResult{Kind: "page", Error: "gone"}, readOutcome{SourceError, "gone", false, 0}},
		{readResult{Kind: "page", Error: strings.Repeat("x", 1999) + "é"}, readOutcome{SourceError, strings.Repeat("x", 1999), false, 0}},
		{readResult{Kind: "git", Failed: []string{"a: b", "c: d"}, Of: 9}, readOutcome{SourceReady, "2 of 9 files not added: a: b (and 1 more)", true, 0}},
	} {
		if got := call(t, outcome, c.in); got != c.want {
			t.Errorf("%+v: %+v", c.in, got)
		}
	}
}

func TestBatches(t *testing.T) {
	w := func(hash string, chars int) waiting { return waiting{hash, chars} }
	for _, c := range []struct {
		name string
		in   round
		reqs [][]int
		from []int
	}{
		{"nothing", round{Requests: 2, PerRequest: 2, Chars: 10}, nil, nil},
		{"a repeated text goes once", round{Chunks: []waiting{w("a", 1), w("b", 1), w("a", 1)}, Requests: 2, PerRequest: 2, Chars: 10}, [][]int{{0, 1}}, []int{0, 0, 0}},
		{"one known already", round{Chunks: []waiting{w("a", 1), w("b", 1)}, Have: []string{"a"}, Requests: 2, PerRequest: 2, Chars: 10}, [][]int{{1}}, []int{-1, 0}},
		{"full requests, the rest waits", round{Chunks: []waiting{w("a", 1), w("b", 1), w("c", 1)}, Requests: 1, PerRequest: 2, Chars: 10}, [][]int{{0, 1}}, []int{0, 0}},
		{"too long for one request", round{Chunks: []waiting{w("a", 6), w("b", 6), w("c", 99)}, Requests: 9, PerRequest: 9, Chars: 10}, [][]int{{0}, {1}, {2}}, []int{0, 1, 2}},
	} {
		got := call(t, batches, c.in)
		if !slices.EqualFunc(got.Requests, c.reqs, slices.Equal) || !slices.Equal(got.From, c.from) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestFuse(t *testing.T) {
	got := call(t, fuse, rankings{Keyword: []string{"b", "a"}, Meaning: []string{"c", "a"}})
	if len(got) != 3 || got[0].ID != "a" || got[1].ID != "b" || got[2].ID != "c" || got[0].Score != 2.0/62 || got[1].Score != 1.0/61 {
		t.Fatalf("%+v", got) // a is in both; b and c tie, so they go by id
	}
}
