package llmsearch

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The parts written in Blood as the app runs them, on real documents:
//
//	go test -run '^$' -bench Blood -count 10 . | tee new.txt && go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt

// webPages are the pages that come with Go: its specification and its assembler's guide.
func webPages(t testing.TB) map[string]string {
	return readAll(t, filepath.Join(runtime.GOROOT(), "doc", "*.html"))
}

func readAll(t testing.TB, pattern string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no files match %s: %v", pattern, err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	return out
}

func BenchmarkBloodPage(b *testing.B) {
	for name, body := range webPages(b) {
		b.Run(filepath.Base(name), func(b *testing.B) {
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := pageText(b.Context(), page{Path: "/", ContentType: "text/html"}, body); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(filepath.Base(name)+"/go", func(b *testing.B) {
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for b.Loop() {
				goHTML(body)
			}
		})
	}
}

func BenchmarkBloodSplit(b *testing.B) {
	for name, text := range readAll(b, "../../docs/extensions.md") {
		b.Run(filepath.Base(name), func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				bloodSplit(b, KindMarkdown, text)
			}
		})
		b.Run(filepath.Base(name)+"/go", func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				split(KindMarkdown, text)
			}
		})
	}
}

// A call with next to no work is the bridge's own cost.
func BenchmarkBloodCall(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := interval(b.Context(), "day"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBloodSearch(b *testing.B) {
	ids := make([]string, 60)
	for i := range ids {
		ids[i] = "chunk0000000" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ftsQuery(b.Context(), "how do I install it on a small board"); err != nil {
			b.Fatal(err)
		}
		if _, err := fuse(b.Context(), rankings{Keyword: ids[:40], Meaning: ids[20:]}); err != nil {
			b.Fatal(err)
		}
	}
}
