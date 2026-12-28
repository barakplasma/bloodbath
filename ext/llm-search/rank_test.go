package llmsearch

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// The same tests run on the Go and the Blood ranking (-tags blood).

func TestTopRows(t *testing.T) {
	nan := float32(math.NaN())
	rows := []float32{1, 0, 3, 0, nan, 0, 3, 1, 2, 0}
	for _, c := range []struct {
		name string
		skip []byte
		n    int
		want []uint32
	}{
		{"best first, ties in order, no NaN", nil, 10, []uint32{1, 3, 4, 0}},
		{"only n", nil, 2, []uint32{1, 3}},
		{"skipped", []byte{0, 1, 0, 0, 1}, 10, []uint32{3, 0}},
		{"none", nil, 0, nil},
	} {
		ids, scores := topRows(rows, []float32{1, 0}, c.skip, c.n)
		if !slices.Equal(ids, c.want) || len(scores) != len(ids) {
			t.Errorf("%s: got %v %v, want %v", c.name, ids, scores, c.want)
		}
	}
	if ids, _ := topRows(nil, []float32{1}, nil, 5); len(ids) != 0 {
		t.Errorf("no rows: got %v", ids)
	}
	defer func() {
		if recover() == nil {
			t.Error("a skip shorter than the rows didn't panic")
		}
	}()
	topRows(rows, []float32{1, 0}, []byte{0}, 5)
}

// Whole numbers add up exactly in any order, so both rankings must give what a full sort gives.
func TestTopRowsMatchesSort(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		dim, count, n := 1+r.IntN(100), r.IntN(60), 1+r.IntN(30)
		rows, q := make([]float32, dim*count), make([]float32, dim)
		for i := range rows {
			rows[i] = float32(r.IntN(5) - 2)
		}
		for i := range q {
			q[i] = float32(r.IntN(5) - 2)
		}
		dots, want := make([]float32, count), make([]uint32, count)
		for i := range want {
			want[i] = uint32(i)
			for j := range q {
				dots[i] += rows[i*dim+j] * q[j]
			}
		}
		slices.SortStableFunc(want, func(a, b uint32) int { return int(dots[b] - dots[a]) })
		want = want[:min(n, count)]
		ids, scores := topRows(rows, q, nil, n)
		if !slices.Equal(ids, want) {
			t.Fatalf("dim %d, %d rows, best %d: got %v, want %v", dim, count, n, ids, want)
		}
		for i, id := range ids {
			if scores[i] != dots[id] {
				t.Fatalf("row %d scored %v, want %v", id, scores[i], dots[id])
			}
		}
	}
}

func TestSemantic(t *testing.T) {
	a, b := &vecCache{byDim: map[int]*matrix{}}, &vecCache{byDim: map[int]*matrix{}}
	a.add("a1", "docs/x", []float32{1, 0})
	a.add("a2", "blog/x", []float32{.5, 0})
	a.add("long", "docs/x", []float32{9, 9, 9})
	b.add("b1", "docs/y", []float32{.75, 0})
	for _, c := range []struct {
		prefix string
		n      int
		want   string
	}{{"", 5, "[a1 b1 a2]"}, {"", 2, "[a1 b1]"}, {"docs/", 5, "[a1 b1]"}, {"none", 5, "[]"}} {
		got := []string{}
		for _, h := range semantic([]*vecCache{a, b}, []float32{1, 0}, c.prefix, c.n) {
			got = append(got, h.id)
		}
		if fmt.Sprint(got) != c.want {
			t.Errorf("prefix %q, n %d: got %v, want %s", c.prefix, c.n, got, c.want)
		}
	}
}

func BenchmarkSemantic(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, count := range []int{1000, 10000, 50000} {
		for _, dim := range []int{768, 1536} {
			vec := func() []float32 {
				v := make([]float32, dim)
				for i := range v {
					v[i] = r.Float32() - .5
				}
				return normalize(v)
			}
			c := &vecCache{byDim: map[int]*matrix{}}
			for i := range count {
				c.add(fmt.Sprint(i), "doc", vec())
			}
			q := vec()
			b.Run(fmt.Sprintf("chunks=%d/dim=%d", count, dim), func(b *testing.B) {
				for b.Loop() {
					semantic([]*vecCache{c}, q, "", 20)
				}
			})
		}
	}
}
