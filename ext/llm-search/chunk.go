package llmsearch

import (
	"bytes"
	"context"
	_ "embed"
	"path"
	"strings"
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

var codeExts = map[string]bool{
	".go": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".jsx": true, ".py": true,
	".rb": true, ".rs": true, ".java": true, ".kt": true, ".swift": true, ".c": true, ".h": true, ".cc": true,
	".cpp": true, ".hpp": true, ".cs": true, ".php": true, ".sh": true, ".bash": true, ".zsh": true, ".sql": true,
	".lua": true, ".dart": true, ".scala": true, ".svelte": true, ".vue": true, ".css": true, ".scss": true,
	".html": true, ".ejs": true, ".ets": true, ".yaml": true, ".yml": true, ".toml": true, ".json": true,
}

// kindOf is the splitter for a document name.
func kindOf(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case ext == ".md" || ext == ".mdx" || ext == ".markdown":
		return KindMarkdown
	case codeExts[ext]:
		return KindCode
	}
	return KindText
}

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
	Text    string `json:"text"`
}

//go:generate go run pocketone.dev/ext/extkit/blood/build blood/chunk

//go:embed blood/chunk/llm_search_chunk.wasm
var chunkWasm []byte

type chunkInput struct {
	Markdown bool   `json:"markdown"`
	Text     string `json:"text"`
	Target   int    `json:"target"`
	Max      int    `json:"max"`
}

// splitDoc is split in blood/chunk/chunk.blood.
var splitDoc = blood.Func[chunkInput, []piece](blood.New("llm-search chunk", chunkWasm), "split")

// split cuts a document into chunks.
func split(kind, text string) ([]piece, error) {
	return splitDoc(context.Background(), chunkInput{Markdown: kind == KindMarkdown, Text: text, Target: ChunkTarget, Max: ChunkMax})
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
