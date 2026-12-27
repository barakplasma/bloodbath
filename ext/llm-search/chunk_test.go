package llmsearch

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pocketone.dev/ext/extkit/blood/bloodtest"
)

func TestChunkFresh(t *testing.T) { bloodtest.Fresh(t, chunkWasm, "blood/chunk") }

func sameSplit(t *testing.T, kind, text string) {
	t.Helper()
	got, err := split(kind, text)
	if want := goSplit(kind, text); err != nil || !slices.Equal(got, want) {
		t.Fatalf("%s %q:\n%+v\nwant\n%+v\n(%v)", kind, text, got, want, err)
	}
}

// The Blood chunker cuts what the Go one did, the same: the repository's own docs, and documents made of what it looks
// for in any order.
func TestSplitAsGo(t *testing.T) {
	docs, err := filepath.Glob("../../docs/*.md")
	if err != nil || len(docs) == 0 {
		t.Fatal(docs, err)
	}
	more, _ := filepath.Glob("../*/README.md")
	for _, f := range append(docs, more...) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sameSplit(t, KindMarkdown, string(raw))
		sameSplit(t, KindText, string(raw))
	}
	parts := []string{"\n", "\n", "\n\n", "\r\n", "\r", " ", "\t", "\v", "\f", "\u00a0", "\u2003", "\u0085", "#", "##", "# ", "## ", "\n# ", "\n## ",
		"\n####### ", "```", "~~~", "\n```\n", "---", "\n---\n", "...", "title:", "title: \"A 'b'\"", "[", "]", "](", "(", ")", "!", "![a](b)", "[a](b)", "<", ">",
		"<a>", "`", "*", "**", "_", "__", "-", "a", "B", "9", "é", "🩸", "Guide", "\nGuide", strings.Repeat("word ", 300), strings.Repeat("é", 2100),
		strings.Repeat("x", 3999), strings.Repeat("line\n", 700), strings.Repeat("🩸", 1001)}
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		var b strings.Builder
		if r.IntN(4) == 0 {
			b.WriteString("---\n")
		}
		for range r.IntN(30) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		sameSplit(t, []string{KindMarkdown, KindText}[r.IntN(2)], b.String())
	}
}

// FuzzSplit is TestSplitAsGo for any text: go test -fuzz FuzzSplit
func FuzzSplit(f *testing.F) {
	f.Add("---\ntitle: x\n---\n# A [b](c) `d`\n\ntext\n\n## **A**\n```\n# no\n```\n")
	f.Fuzz(func(t *testing.T, text string) {
		if !isText([]byte(text)) {
			t.Skip()
		}
		sameSplit(t, KindMarkdown, text)
		sameSplit(t, KindText, text)
	})
}

func BenchmarkSplit(b *testing.B) {
	raw, err := os.ReadFile("../../docs/extensions.md")
	if err != nil {
		b.Fatal(err)
	}
	text := string(raw)
	b.Run("blood", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		for b.Loop() {
			if _, err := split(KindMarkdown, text); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("go", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		for b.Loop() {
			goSplit(KindMarkdown, text)
		}
	})
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]string{"a/b.md": KindMarkdown, "x.MDX": KindMarkdown, "main.go": KindCode,
		"notes.txt": KindText, "README": KindText, "app.ets": KindCode} {
		if got := call(t, admit, arrival{Name: name}).Kind; got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if isText([]byte("a\x00b")) || isText([]byte{0xff, 0xfe}) || !isText([]byte("héllo")) {
		t.Fatal("isText")
	}
}

// Markdown splits at headings (not inside fenced code), each chunk with its heading path and lines.
func TestSplitMarkdown(t *testing.T) {
	doc := `---
title: "Guide"
---
Intro text.

# Install

Get it.

## macOS

` + "```sh\n# not a heading\nbrew install x\n```" + `

### Notes
Some notes.

## Linux

Use the script.
`
	got, err := split(KindMarkdown, doc)
	if err != nil {
		t.Fatal(err)
	}
	var heads []string
	for _, p := range got {
		heads = append(heads, p.Heading)
	}
	want := "Guide|Guide › Install|Guide › Install › macOS|Guide › Install › macOS › Notes|Guide › Install › Linux"
	if strings.Join(heads, "|") != want {
		t.Fatalf("headings %q", heads)
	}
	if !strings.Contains(got[2].Text, "# not a heading") || got[2].Start != 12 || got[2].End != 15 {
		t.Fatalf("macOS chunk: %+v", got[2])
	}
	if got[0].Text != "Intro text." || got[0].Start != 4 {
		t.Fatalf("intro: %+v", got[0])
	}
}

// Paragraphs pack up to ChunkTarget; nothing passes ChunkMax, even one very long line.
func TestPack(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString(strings.Repeat("word ", 40) + "\n\n") // 200 bytes a paragraph
	}
	b.WriteString(strings.Repeat("x", 9000) + "\n")
	got, err := split(KindText, b.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 6 {
		t.Fatalf("%d chunks", len(got))
	}
	for i, p := range got {
		if len(p.Text) > ChunkMax {
			t.Fatalf("chunk %d is %d bytes", i, len(p.Text))
		}
		if p.Start < 1 || p.End < p.Start {
			t.Fatalf("chunk %d lines %d-%d", i, p.Start, p.End)
		}
	}
	if got[0].Start != 1 || len(got[0].Text) > ChunkTarget {
		t.Fatalf("first: %d-%d %d bytes", got[0].Start, got[0].End, len(got[0].Text))
	}
	last := got[len(got)-1]
	if last.Start != 101 || !strings.HasPrefix(last.Text, "x") {
		t.Fatalf("the long line's last piece: %+v", last.Start)
	}
}
