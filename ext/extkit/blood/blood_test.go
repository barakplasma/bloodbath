package blood_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/blood"
	"pocketone.dev/ext/extkit/blood/bloodtest"
)

//go:generate go run ./build testdata/probe

//go:embed testdata/probe/probe.wasm
var probe []byte

var ctx = context.Background()

func TestFresh(t *testing.T) { bloodtest.Fresh(t, probe, "testdata/probe") }

type order struct {
	Item  string   `json:"item"`
	Count int64    `json:"count"`
	Notes []string `json:"notes"`
	Price *float64 `json:"price"`
}

// Every kind of value arrives and returns as it left.
func TestValues(t *testing.T) {
	echo := blood.Func[order, order](blood.New("probe", probe), "echo")
	price := 0.1
	for _, in := range []order{
		{Notes: []string{}},
		{Item: "naïve \"q\" \\ \n\x00 🩸", Count: -1 << 63, Notes: []string{"", "ß"}, Price: &price},
		{Item: strings.Repeat("long ", 1<<18), Count: 1<<63 - 1, Notes: []string{"x"}},
	} {
		if out, err := echo(ctx, in); err != nil || !reflect.DeepEqual(out, in) {
			t.Errorf("%.60v came back as %.60v (%v)", in, out, err)
		}
	}
	if out, err := echo(ctx, order{}); err != nil || out.Notes == nil {
		t.Errorf("a nil slice is an empty list: %v, %v", out, err)
	}
	if _, err := echo(ctx, order{Item: "\xff"}); err == nil {
		t.Error("invalid UTF-8 passed without an error")
	}
	wrong := blood.Func[string, order](blood.New("probe", probe), "echo")
	if _, err := wrong(ctx, "x"); !errors.Is(err, &extkit.Error{Code: "bad_component_input"}) {
		t.Errorf("another type: %v", err)
	}
	if _, err := blood.Func[int, int](blood.New("probe", probe), "nope")(ctx, 1); err == nil || !strings.Contains(err.Error(), "go_nope") {
		t.Errorf("no such function: %v", err)
	}
}

// Blood calls Go, which may call the component again; Go's errors come back through Blood as they were.
// A text crosses beside the JSON as it is, valid UTF-8 or not.
func TestText(t *testing.T) {
	repeat := blood.TextFunc[int, int](blood.New("probe", probe), "repeat")
	for _, text := range []string{"", "x", "naïve \"q\" \\ \n\x00 🩸", "\xff\xfe", strings.Repeat("long ", 1<<18)} {
		for _, n := range []int{0, 1, 3} {
			if size, out, err := repeat(ctx, n, text); err != nil || size != len(text) || out != strings.Repeat(text, n) {
				t.Errorf("%.20q %d times: %d, %.60q (%v)", text, n, size, out, err)
			}
		}
	}
	if _, out, err := repeat(ctx, 10, "x"); out != "" || !errors.Is(err, &extkit.Error{Code: "too_many"}) {
		t.Errorf("%q %v", out, err)
	}
	if _, _, err := repeat(ctx, -1, "x"); !errors.Is(err, &extkit.Error{Code: "bad_component_input"}) {
		t.Errorf("another type: %v", err)
	}
	if _, _, err := blood.TextFunc[int, string](blood.New("probe", probe), "repeat")(ctx, 1, "x"); err == nil {
		t.Error("an answer of another type passed")
	}
}

func TestHost(t *testing.T) {
	type total struct {
		Units int64    `json:"units"`
		From  []string `json:"from"`
	}
	var c *blood.Component
	at := func(ctx context.Context, i uint64) (int64, error) { return blood.Func[uint64, int64](c, "at")(ctx, i) }
	gone := fmt.Errorf("stock: %w", &extkit.Error{Code: "not_found", Message: "no gone", Status: 404})
	c = blood.New("probe", probe, blood.Host("stock", func(ctx context.Context, item string) (int64, error) {
		switch item {
		case "gone":
			return 0, gone
		case "panic":
			panic("in Go")
		case "trap":
			return at(ctx, 99)
		}
		return at(ctx, uint64(len(item)))
	}))
	sum := blood.Func[[]string, total](c, "total")
	if got, err := sum(ctx, []string{"a", "", "bb"}); err != nil || got.Units != 2+1+3 || len(got.From) != 3 {
		t.Errorf("%+v, %v", got, err)
	}
	var e *extkit.Error
	if _, err := sum(ctx, []string{"a", "gone"}); !errors.As(err, &e) || e.Status != 404 || e.Code != "not_found" || e.Message != "no gone" || !errors.Is(err, gone) {
		t.Errorf("a Go error through Blood: %v", err)
	}
	for _, item := range []string{"panic", "trap"} {
		if _, err := sum(ctx, []string{item}); err == nil {
			t.Errorf("no error after a %s in a Go function", item)
		}
	}
	if _, err := blood.Func[[]string, total](blood.New("probe", probe), "total")(ctx, []string{"a"}); err == nil || !strings.Contains(err.Error(), `"stock"`) {
		t.Errorf("a Go function it wasn't given: %v", err)
	}
	if got, err := sum(ctx, []string{"a"}); err != nil || got.Units != 2 {
		t.Errorf("after the failures: %+v, %v", got, err)
	}
}

// A trap, a loop that never ends or too much memory costs its own call only.
func TestFailuresStayInTheirCall(t *testing.T) {
	c := blood.New("probe", probe)
	at, spin, hold := blood.Func[uint64, int64](c, "at"), blood.Func[uint64, uint64](c, "spin"), blood.Func[uint64, uint64](c, "hold")
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			got, err := at(ctx, uint64(i%4))
			if i%4 == 3 {
				if err == nil || !strings.Contains(err.Error(), "probe.at") {
					t.Errorf("a trap: %v", err)
				}
			} else if err != nil || got != int64(i%4)+1 {
				t.Errorf("at(%d) = %d, %v", i%4, got, err)
			}
		})
	}
	wg.Wait()
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := spin(short, 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a loop: %v", err)
	}
	if _, err := at(short, 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ctx was over: %v", err)
	}
	if _, err := hold(ctx, 2<<30); err == nil {
		t.Error("2 GiB passed the limit")
	}
	if got, err := hold(ctx, 32<<20); err != nil || got != 32<<20+7 {
		t.Errorf("32 MiB: %d, %v", got, err)
	}
	if got, err := at(ctx, 0); err != nil || got != 1 {
		t.Errorf("after the failures: %d, %v", got, err)
	}
}

func BenchmarkCall(b *testing.B) {
	at := blood.Func[uint64, int64](blood.New("probe", probe), "at")
	for b.Loop() {
		if _, err := at(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFirstCall(b *testing.B) {
	for b.Loop() {
		if _, err := blood.Func[uint64, int64](blood.New("probe", probe), "at")(ctx, 1); err != nil {
			b.Fatal(err)
		}
	}
}
