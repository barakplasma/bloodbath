package llmsearch

import (
	"bytes"
	"context"
	"unicode/utf8"

	"pocketone.dev/ext/extkit/blood"
)

// Document kinds: they pick the splitter.
const (
	KindMarkdown = "markdown"
	KindCode     = "code"
	KindText     = "text"
)

// Chunk sizes, in bytes (about four per token): pieces are packed up to ChunkTarget and never pass ChunkMax.
const (
	ChunkTarget = 2000
	ChunkMax    = 4000
)

// isText reports whether b is UTF-8 text without NUL bytes.
func isText(b []byte) bool {
	return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0
}

// tokens estimates a text's size in tokens.
func tokens(s string) int { return (len(s) + 3) / 4 }

// piece is one chunk before it's stored.
type piece struct {
	Heading string `json:"heading"`
	Anchor  string `json:"anchor"` // the id of the section's heading (H2-H6), as a Markdown renderer gives it; "" for the top
	Start   int    `json:"start"`  // 1-based lines, inclusive
	End     int    `json:"end"`
	Text    string `json:"-"`
	At      int    `json:"at"` // where Text is in what the chunker wrote
	Len     int    `json:"len"`
}

type chunkInput struct {
	Markdown bool `json:"markdown"`
	Target   int  `json:"target"`
	Max      int  `json:"max"`
}

var splitDoc = blood.TextFunc[chunkInput, []piece](logic, "split") // blood/search/chunk.blood

// split cuts a document into chunks.
func split(kind, text string) ([]piece, error) {
	pieces, all, err := splitDoc(context.Background(), chunkInput{Markdown: kind == KindMarkdown, Target: ChunkTarget, Max: ChunkMax}, text)
	for i, p := range pieces {
		pieces[i] = piece{Heading: p.Heading, Anchor: p.Anchor, Start: p.Start, End: p.End, Text: all[p.At : p.At+p.Len]}
	}
	return pieces, err
}

// embedText is what's embedded for a chunk: its section's heading path, then its text, so a chunk that says "Run it
// with --dir" still matches a question about the section it's in. The document's name is left out, so the same content
// embeds the same wherever it lives (a loose file, the same file in a zip, another bucket) and its vector is reused.
func embedText(p piece) string {
	if p.Heading == "" {
		return p.Text
	}
	return p.Heading + "\n\n" + p.Text
}
