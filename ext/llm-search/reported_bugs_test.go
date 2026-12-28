package llmsearch

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	searchv1 "pocketone.dev/ext/contracts/llm/search/v1"
	"pocketone.dev/ext/extkit"
)

// Search bugs 8 to 15 of pull request 23, reported by barakplasma. 8 to 12 are that pull request's model_test.go.

func setModel(t *testing.T, s searchv1.Search, m string) {
	t.Helper()
	if _, err := s.SetModel(ctx, extkit.Internal, searchv1.ModelInput{Model: m}); err != nil {
		t.Error(err)
	}
}

// allFrom fails unless every chunk's vector is from model m and every document is ready.
func allFrom(t *testing.T, app core.App, s searchv1.Search, m string) {
	t.Helper()
	st, err := s.Status(ctx, extkit.Internal)
	if err != nil {
		t.Fatal(err)
	}
	if st.Model != m || st.Chunks == 0 || st.Embedded != st.Chunks {
		t.Errorf("model %s: %d of %d chunks have its vectors", st.Model, st.Embedded, st.Chunks)
	}
	docs, err := app.FindAllRecords(DocumentsCollection)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if d.GetString("status") != StatusReady {
			t.Errorf("%s is %s (%s)", d.GetString("name"), d.GetString("status"), d.GetString("error"))
		}
	}
}

func TestReported08SetModelDuringEmbedding(t *testing.T) {
	app, fe, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "old.md", guide)
	drain(t, app)
	add(t, s, "b", "new.txt", "a heron stands in the marsh")
	fe.during = func() { setModel(t, s, "p/dear") }
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestReported09SetModelDuringFailedEmbedding(t *testing.T) {
	app, fe, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "new.txt", "a heron stands in the marsh")
	fe.during, fe.failNext = func() { setModel(t, s, "p/dear") }, badRequest("the old model is gone")
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestReported10SetModelDuringAdd(t *testing.T) {
	app, _, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "one.txt", "a heron stands in the marsh")
	drain(t, app)
	// the same content again reuses its vector; the model changes while the add waits to write
	sv := of(app)
	sv.work.Lock()
	added, changed := make(chan error, 1), make(chan struct{})
	go func() {
		_, err := s.Add(ctx, extkit.Internal, searchv1.AddInput{Bucket: "b", Name: "two.txt", Text: "a heron stands in the marsh"})
		added <- err
	}()
	time.Sleep(200 * time.Millisecond)
	go func() { setModel(t, s, "p/dear"); close(changed) }()
	select {
	case <-changed:
	case <-time.After(200 * time.Millisecond): // it waits for the add
	}
	sv.work.Unlock()
	<-changed
	if err := <-added; err != nil {
		t.Fatal(err)
	}
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestReported11SetModelDuringPick(t *testing.T) {
	app, fe, s := setup(t)
	fe.listing = func() { setModel(t, s, "p/dear") }
	if m, err := of(app).currentModel(ctx); err != nil || m != "p/dear" {
		t.Fatalf("picked %q over the model that was set (%v)", m, err)
	}
}

// A switch that fails half way is done in full by the next try.
func TestReported12SetModelRetry(t *testing.T) {
	app, _, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "one.txt", "a heron stands in the marsh")
	drain(t, app)
	rename := func(from, to string) {
		if _, err := app.DB().NewQuery("ALTER TABLE " + from + " RENAME TO " + to).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	rename(DocumentsCollection, "away")
	if _, err := s.SetModel(ctx, extkit.Internal, searchv1.ModelInput{Model: "p/dear"}); err == nil {
		t.Fatal("no error without the documents table")
	}
	rename("away", DocumentsCollection)
	setModel(t, s, "p/dear")
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

// 13: an inline tag doesn't end a word.
func TestReported13InlineTagsKeepWords(t *testing.T) {
	for page, want := range map[string]string{
		"<p>un<b>believ</b>able</p>":           "unbelievable",
		`<p>see <a href="x">go.dev</a>.</p>`:   "see go.dev.",
		"<p>call <code>f</code>(<i>x</i>)</p>": "call f(x)",
		"<header>Site</header><p>a</p>":        "Site\n\na",
		"<p>a<br>b <i> c</i><img src=x>d</p>":  "a\nb c d",
		"<p>x<b> </b>y</p>":                    "x y",
		"<p>two <b>bold</b> words</p><p>x</p>": "two bold words\n\nx",
	} {
		if got := strings.TrimSpace(htmlToMarkdown(page)); got != want {
			t.Errorf("%s\n got %q\nwant %q", page, got, want)
		}
	}
}

// 14: headings and code blocks by CommonMark's rules, with the ids Pages gives (headingIDs in ext/pages/markdown.go).
func TestReported14MarkdownHeadings(t *testing.T) {
	for _, c := range []struct{ name, doc, heading, anchor string }{
		{"closing marks need a space", "## C#\n\ntext", "C#", "c"},
		{"indented heading", "  ## In\n\ntext", "In", "in"},
		{"longer fence", "## Out\n\n````\n```\n## no\n```\n````", "Out", "out"},
		{"a fence line with more on it stays inside", "## Out\n\n```\n```js\n## no\n```", "Out", "out"},
		{"code marks in a line of text", "## Out\n\n```a``` b", "Out", "out"},
		{"a link's address counts", "## See [it](/x)\n\ntext", "See [it](/x)", "see-itx"},
		{"spaces around a dash", "## a - b\n\ntext", "a - b", "a---b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := split(KindMarkdown, c.doc)
			if len(p) != 1 || p[0].Heading != c.heading || p[0].Anchor != c.anchor {
				t.Errorf("want one chunk under %q #%s, got %+v", c.heading, c.anchor, p)
			}
		})
	}
}

// 15: headings with one name take about as long as headings with different names.
func TestReported15RepeatedHeadings(t *testing.T) {
	timed := func(same bool) time.Duration {
		var b strings.Builder
		for i := range 5000 {
			b.WriteString("## Same")
			if !same {
				b.WriteString(strconv.Itoa(i))
			}
			b.WriteString("\n\nx\n\n")
		}
		start := time.Now()
		split(KindMarkdown, b.String())
		return time.Since(start)
	}
	different, same := timed(false), timed(true)
	t.Logf("5,000 headings: different names %s, one name %s", different, same)
	if same > 20*different {
		t.Errorf("one name takes %d times as long", same/different)
	}
}
