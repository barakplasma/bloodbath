package llmsearch

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmtext "github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The other tests hold the Blood code to the Go it replaced, which had bugs of its own. These hold it to the parsers
// that define the formats: a browser's for HTML, and for Markdown the one Pages renders with.

// wordsOf are the text's words, without what the Markdown adds.
func wordsOf(s string) []string {
	return slices.DeleteFunc(strings.Fields(s), func(w string) bool {
		return strings.Trim(w, "#") == "" || w == "-" || w == "|" || w == "```"
	})
}

var dropped = []atom.Atom{atom.Script, atom.Style, atom.Noscript, atom.Iframe, atom.Svg, atom.Nav, atom.Footer, atom.Template, atom.Form, atom.Button}

var inline = []atom.Atom{atom.A, atom.B, atom.Code, atom.Em, atom.I, atom.Small, atom.Span, atom.Strong, atom.Sub, atom.Sup}

// parsedWords are the words a reader of the parsed page sees: an inline element doesn't cut one.
func parsedWords(t *testing.T, page string) []string {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	var title, body strings.Builder
	var walk func(n *html.Node, out *strings.Builder)
	walk = func(n *html.Node, out *strings.Builder) {
		if n.Type == html.TextNode {
			out.WriteString(n.Data)
		}
		if n.Type == html.ElementNode {
			if slices.Contains(dropped, n.DataAtom) {
				if n.DataAtom != atom.Script && n.DataAtom != atom.Style && n.DataAtom != atom.Noscript && n.DataAtom != atom.Iframe {
					out.WriteByte(' ')
				}
				return
			}
			if n.DataAtom == atom.Title {
				out = &title
			}
			if !slices.Contains(inline, n.DataAtom) {
				out.WriteByte(' ')
				defer out.WriteByte(' ')
			}
		}
		for c := range n.ChildNodes() {
			walk(c, out)
		}
	}
	walk(doc, &body)
	out := wordsOf(body.String())
	if title.Len() > 0 {
		out = slices.Concat([]string{"---", "title:"}, wordsOf(title.String()), []string{"---"}, out)
	}
	return out
}

func sameWords(t *testing.T, name, page string) {
	t.Helper()
	got, want := wordsOf(pageOf(t, page)), parsedWords(t, page)
	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || got[i] != want[i] {
			near := func(w []string) []string { return w[min(max(i-3, 0), len(w)):min(i+4, len(w))] }
			t.Errorf("%s: word %d\n got %q\nwant %q", name, i, near(got), near(want))
			return
		}
	}
}

func TestHTMLWords(t *testing.T) {
	for name, page := range webPages(t) {
		sameWords(t, name, page)
	}
	r := rand.New(rand.NewPCG(1, 2))
	var nest func(depth int) string
	nest = func(depth int) string {
		var b strings.Builder
		for range r.IntN(4) {
			if depth == 0 || r.IntN(2) == 0 {
				b.WriteString([]string{"a", "b.", "é", " ", "\n", "&amp;", "&nbsp;", "&#33;", "two words", "<!-- no -->", "<br>", "(x)"}[r.IntN(12)])
				continue
			}
			tag := []string{"b", "code", "a", "span", "em", "div", "section", "nav", "aside", "footer", "h2", "ul", "li", "blockquote", "script", "style", "pre",
				"details", "summary", "figure", "figcaption", "header", "address", "hr", "title"}[r.IntN(24)]
			switch tag {
			case "hr":
				b.WriteString("<hr>")
			case "script", "style":
				b.WriteString("<" + tag + ">if (a < b) {}</" + tag + ">")
			default:
				b.WriteString("<" + tag + ">" + nest(depth-1) + "</" + tag + ">")
			}
		}
		return b.String()
	}
	for range 3000 {
		page := nest(4)
		if sameWords(t, page, page); t.Failed() {
			return
		}
	}
}

var headingBreak = regexp.MustCompile(`[\s\x{a0}]*\n[\s\x{a0}]*`)

type mdHeading struct {
	line, end, level int // its first and last line
	id, text         string
}

// pagesIDs is Pages' rule for a heading's id (ext/pages/markdown.go, SPEC 4.4), which its links need.
type pagesIDs map[string]int

var idStrip, idSpaces = regexp.MustCompile(`[^a-z0-9\-_ ]`), regexp.MustCompile(`\s+`)

func (seen pagesIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	id := idStrip.ReplaceAllString(strings.ToLower(strings.TrimSpace(string(value))), "")
	id = cmp.Or(strings.Trim(idSpaces.ReplaceAllString(id, "-"), "-"), "section")
	if n, ok := seen[id]; ok {
		seen[id] = n + 1
		return fmt.Appendf(nil, "%s-%d", id, n+1)
	}
	seen[id] = 0
	return []byte(id)
}

func (seen pagesIDs) Put(value []byte) { seen[string(value)] = 0 }

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID())).Parser()

// renderedHeadings are the document's headings as Pages renders them, the ones in lists too.
func renderedHeadings(doc string) []mdHeading {
	src := []byte(doc)
	var out []mdHeading
	root := markdown.Parse(gmtext.NewReader(src), parser.WithContext(parser.NewContext(parser.WithIDs(pagesIDs{}))))
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			text, line := "", 1+strings.Count(doc[:h.Pos()], "\n")
			end := line
			if n := h.Lines().Len(); n > 0 {
				text = headingBreak.ReplaceAllString(strings.TrimSpace(string(h.Lines().Value(src))), " ")
				start := h.Lines().At(0).Start
				if before := doc[:start]; !strings.Contains(before[strings.LastIndexByte(before, '\n')+1:], "#") {
					end += n // the line under it
				}
			}
			id, _ := h.AttributeString("id")
			out = append(out, mdHeading{line, end, h.Level, string(id.([]byte)), text})
		}
		return ast.WalkContinue, nil
	})
	return out
}

// headingPath is what a chunk under the last of these headings carries.
func headingPath(above []mdHeading) (path, anchor string) {
	var open []mdHeading
	for _, h := range above {
		open = append(slices.DeleteFunc(open, func(o mdHeading) bool { return o.level >= h.level }), h)
	}
	var texts []string
	for _, h := range open {
		if h.text != "" {
			texts = append(texts, h.text)
		}
	}
	if n := len(above); n > 0 && above[n-1].level > 1 {
		anchor = above[n-1].id
	}
	return strings.Join(texts, " › "), anchor
}

func bare(s string) string { return strings.Join(strings.Fields(s), "") }

// rightSplit holds every chunk to the document (which has no front matter): the headings it's under, the lines it says
// it's from, and all of the text in some chunk, in order.
func rightSplit(t *testing.T, name, kind, doc string) {
	t.Helper()
	pieces, err := split(kind, doc)
	if err != nil {
		t.Fatal(err)
	}
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	lines := strings.Split(doc, "\n")
	var headings []mdHeading
	if kind == KindMarkdown {
		headings = renderedHeadings(doc)
	}
	bad := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("%s: %s\n%q", name, fmt.Sprintf(format, args...), doc[:min(len(doc), 400)]+" ... "+doc[max(0, len(doc)-200):])
	}
	var all strings.Builder
	last := 1
	for _, p := range pieces {
		if p.Start < last || p.End < p.Start || p.End > len(lines) || len(p.Text) > ChunkMax || bare(p.Text) == "" {
			bad("lines %d-%d of %d, %d bytes", p.Start, p.End, len(lines), len(p.Text))
		}
		last = p.Start
		if !strings.Contains(bare(strings.Join(lines[p.Start-1:p.End], "\n")), bare(p.Text)) {
			bad("lines %d-%d don't hold %q", p.Start, p.End, p.Text)
		}
		n := 0
		for n < len(headings) && headings[n].line < p.Start {
			n++
		}
		if n < len(headings) && headings[n].line <= p.End {
			bad("a heading inside lines %d-%d: %+v", p.Start, p.End, headings[n])
		}
		if path, anchor := headingPath(headings[:n]); p.Heading != path || p.Anchor != anchor {
			bad("lines %d-%d are under %q #%s, want %q #%s", p.Start, p.End, p.Heading, p.Anchor, path, anchor)
		}
		all.WriteString(bare(p.Text))
	}
	for _, h := range headings {
		clear(lines[h.line-1 : h.end])
	}
	if want := bare(strings.Join(lines, "\n")); all.String() != want {
		bad("the chunks hold %d bytes of text, the document %d, %+v", all.Len(), len(want), headings)
	}
}

func TestSplitReference(t *testing.T) {
	for _, pattern := range []string{"../../docs/*.md", "../../*.md", "../*/README.md", "../*/docs/*.md"} {
		for name, doc := range readAll(t, pattern) {
			if raw, rest, ok := strings.Cut(strings.TrimPrefix(doc, "---\n"), "\n---\n"); ok && raw != doc && strings.HasPrefix(doc, "---\n") {
				doc = rest
			}
			rightSplit(t, name, KindMarkdown, doc)
			rightSplit(t, name, KindText, doc)
		}
	}
	r := rand.New(rand.NewPCG(3, 6))
	lines := []string{"", "", "", "text", "# A", "## B", "## B", "### C#", "## D ##", "##no", "####### no", "  ## In", "    # code", "```", "````", "~~~", "~~~~",
		"```go", "``` a`b", "  ```", "    ```", "\t```", "## `f(x)` and **bold**", "## a_b__c", "## [l](u) x", "## é È", "## a - b", "## -", "## <b>t</b>", "##", "## ##", "## F# #",
		"\t# code", "## a\\*b", "## Q&A", "- item", "  - nested", "1. one", "1) ten", "  under it", "    # under it", "    - deeper", "\r", " \t", "\u00a0", "===", "---", "<!--", "-->", "> ## quoted", "- # in an item",
		strings.Repeat("word ", 300), strings.Repeat("é", 2100), strings.Repeat("🩸", 1001), strings.Repeat("line\n", 700)}
	for range 20000 {
		var b strings.Builder
		for range r.IntN(9) {
			b.WriteString(lines[r.IntN(len(lines))] + []string{"\n", "\n", "\n", "\r\n"}[r.IntN(4)])
		}
		if !strings.HasPrefix(b.String(), "---") { // front matter, which Pages reads before the Markdown
			rightSplit(t, "random", KindMarkdown, b.String())
		}
		rightSplit(t, "random", KindText, b.String())
	}
}
