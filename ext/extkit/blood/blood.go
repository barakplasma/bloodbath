// Package blood runs components: parts of an extension written in Blood (https://github.com/anomalyco/blood), compiled
// to WebAssembly and embedded in the Go package that uses them. A component is replaced function by function: Go calls
// an exported Blood function like any Go function ([Func]), and Blood calls back into Go for what is still there
// ([Host]). README.md has the steps.
//
// WebAssembly, and not a C library, because every PocketOne release builds with CGO_ENABLED=0: wazero is Go, runs on
// every release target, and a trap (Blood's panic) is an error of the call it happened in.
package blood

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"

	"pocketone.dev/ext/extkit"
	"pocketone.dev/wazero"
	"pocketone.dev/wazero/api"
)

const (
	maxPages  = 1 << 30 >> 16 // 1 GiB: what one call may use
	keepBytes = 16 << 20      // an instance that grew past this isn't kept: WebAssembly memory never shrinks
)

// compiled holds the machine code of every component, so a second Component of the same bytes compiles nothing.
var compiled = wazero.NewCompilationCache()

// Component is one compiled Blood package. It is safe for concurrent use: calls that overlap run in separate
// instances. An instance is reused, so a component must not keep state between calls.
type Component struct {
	name  string
	start func() error // compiles it, on the first call
	host  map[string]hostFunc
	rt    wazero.Runtime
	mod   wazero.CompiledModule

	mu   sync.Mutex
	idle []*instance
}

// instance is one running copy, which serves a call at a time.
type instance struct {
	api.Module
	funcs map[string]api.Function // looked up once: that costs more than a small call
}

// hostFunc must not keep input, which is the component's memory.
type hostFunc func(ctx context.Context, input []byte) (any, error)

// HostFunc is a Go function a component can call; see [Host].
type HostFunc struct {
	name string
	run  hostFunc
}

// Host gives a component the Go function f as p1.call(name, input). I and O cross as JSON. The error, when it is or
// wraps an *extkit.Error, reaches Blood as a p1.Error with its code and status. ctx is the call's own.
func Host[I, O any](name string, f func(ctx context.Context, in I) (O, error)) HostFunc {
	return HostFunc{name, func(ctx context.Context, input []byte) (any, error) {
		var in I
		if err := json.Unmarshal(input, &in); err != nil {
			return nil, err
		}
		return f(ctx, in)
	}}
}

// New is the component compiled to wasm (by `go generate`; see [Build]). It compiles on its first call.
func New(name string, wasm []byte, host ...HostFunc) *Component {
	c := &Component{name: name, host: map[string]hostFunc{}}
	for _, h := range host {
		c.host[h.name] = h.run
	}
	c.start = sync.OnceValue(func() error {
		ctx := context.Background()
		c.rt = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
			WithCompilationCache(compiled).WithMemoryLimitPages(maxPages).WithCloseOnContextDone(true))
		if err := c.imports(ctx); err != nil {
			return err
		}
		var err error
		c.mod, err = c.rt.CompileModule(ctx, wasm)
		return err
	})
	return c
}

// Func is the Blood function exported as go_<name>, as a Go function. I and O cross as JSON (nil slices as []). An
// error is the *extkit.Error Blood failed with, or says that the component trapped or ctx ended.
func Func[I, O any](c *Component, name string) func(ctx context.Context, in I) (O, error) {
	return func(ctx context.Context, in I) (O, error) {
		var out O
		_, err := c.call(ctx, name, in, "", &out, false)
		return out, err
	}
}

// TextFunc is Func for a function that takes a long text, gives one, or both: the text crosses beside the JSON, as it
// is, which is several times as fast. In Blood it is p1.serve_text. A text that isn't UTF-8 arrives as it is too.
func TextFunc[I, O any](c *Component, name string) func(ctx context.Context, in I, text string) (O, string, error) {
	return func(ctx context.Context, in I, text string) (O, string, error) {
		var out O
		answer, err := c.call(ctx, name, in, text, &out, true)
		return out, answer, err
	}
}

// call is one call in progress, in its context.
type call struct {
	text    string // what the component takes next: the text, then the JSON
	waiting []byte
	beside  bool   // a text is beside the JSON, whose length comes last
	out     any    // what the answer's JSON goes to
	answer  string // the answer's text
	err     error
	replied bool
	hostErr error // the last one a Go function gave the component
}

type callKey struct{}

func (c *Component) call(ctx context.Context, name string, in any, text string, out any, beside bool) (string, error) {
	input, err := json.Marshal(in)
	if err != nil {
		return "", fmt.Errorf("blood: %s.%s: %w", c.name, name, err)
	}
	if beside {
		input = binary.LittleEndian.AppendUint32(input, uint32(len(input)))
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := c.start(); err != nil {
		return "", fmt.Errorf("blood: %s: %w", c.name, err)
	}
	m, err := c.instance(ctx)
	if err != nil {
		return "", fmt.Errorf("blood: %s: %w", c.name, err)
	}
	f := m.funcs[name]
	if f == nil {
		if f = m.ExportedFunction("go_" + name); f == nil {
			c.release(m)
			return "", fmt.Errorf("blood: %s exports no go_%s", c.name, name)
		}
		m.funcs[name] = f
	}
	cl := &call{text: text, waiting: input, beside: beside, out: out}
	if _, err := f.Call(context.WithValue(ctx, callKey{}, cl)); err != nil {
		why := trap(m) // before Close, which frees the memory it reads
		_ = m.Close(context.WithoutCancel(ctx))
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("blood: %s.%s: %s%w", c.name, name, why, err)
	}
	c.release(m)
	if !cl.replied {
		return "", fmt.Errorf("blood: %s.%s didn't reply", c.name, name)
	}
	return cl.answer, cl.err
}

// instance is an idle instance, or a new one.
func (c *Component) instance(ctx context.Context) (*instance, error) {
	c.mu.Lock()
	if n := len(c.idle); n > 0 {
		m := c.idle[n-1]
		c.idle = c.idle[:n-1]
		c.mu.Unlock()
		return m, nil
	}
	c.mu.Unlock()
	m, err := c.rt.InstantiateModule(ctx, c.mod, wazero.NewModuleConfig().WithName("").WithStartFunctions("__wasm_call_ctors"))
	return &instance{m, map[string]api.Function{}}, err
}

func (c *Component) release(m *instance) {
	c.mu.Lock()
	keep := len(c.idle) < runtime.GOMAXPROCS(0) && m.Memory().Size() <= keepBytes
	if keep {
		c.idle = append(c.idle, m)
	}
	c.mu.Unlock()
	if !keep {
		_ = m.Close(context.Background())
	}
}

// imports are the p1_* functions of guest/p1.blood.
func (c *Component) imports(ctx context.Context) error {
	of := func(ctx context.Context) *call { return ctx.Value(callKey{}).(*call) }
	bytes := func(m api.Module, ptr, n uint64) []byte {
		b, ok := m.Memory().Read(api.DecodeU32(ptr), api.DecodeU32(n))
		if !ok {
			panic("a buffer outside the component's memory")
		}
		return b
	}
	i32 := func(n int) []api.ValueType { return slices.Repeat([]api.ValueType{api.ValueTypeI32}, n) }
	b := c.rt.NewHostModuleBuilder("env")
	// each takes its arguments from the stack, where its result goes
	fn := func(name string, params, results int, f func(ctx context.Context, m api.Module, stack []uint64)) {
		b.NewFunctionBuilder().WithGoModuleFunction(api.GoModuleFunc(f), i32(params), i32(results)).Export(name)
	}
	fn("p1_size", 0, 1, func(ctx context.Context, _ api.Module, stack []uint64) {
		cl := of(ctx)
		stack[0] = api.EncodeU32(uint32(len(cl.text) + len(cl.waiting)))
	})
	fn("p1_take", 2, 0, func(ctx context.Context, m api.Module, stack []uint64) {
		cl := of(ctx)
		to := bytes(m, stack[0], stack[1])
		copy(to[copy(to, cl.text):], cl.waiting)
		cl.text, cl.waiting = "", nil
	})
	fn("p1_reply", 3, 0, func(ctx context.Context, m api.Module, stack []uint64) {
		cl, raw := of(ctx), bytes(m, stack[1], stack[2])
		cl.replied = true
		if api.DecodeU32(stack[0]) == 0 {
			cl.err = readError(raw)
			if cl.hostErr != nil && string(writeError(cl.err)) == string(writeError(cl.hostErr)) {
				cl.err = cl.hostErr // passed on: the caller gets the error itself, for errors.Is
			}
			return
		}
		if cl.beside {
			end := len(raw) - 4
			at := end - int(binary.LittleEndian.Uint32(raw[end:]))
			cl.answer, raw = string(raw[:at]), raw[at:end]
		}
		if err := json.Unmarshal(raw, cl.out); err != nil {
			cl.err = fmt.Errorf("blood: an answer of %s: %w", c.name, err)
		}
	})
	fn("p1_call", 4, 1, func(ctx context.Context, m api.Module, stack []uint64) {
		name := string(bytes(m, stack[0], stack[1]))
		out, err := any(nil), error(fmt.Errorf("%s was given no Go function %q", c.name, name))
		if run := c.host[name]; run != nil {
			out, err = run(ctx, bytes(m, stack[2], stack[3]))
		}
		cl := of(ctx)
		if err == nil {
			cl.waiting, err = json.Marshal(out)
		}
		stack[0] = 1
		if err != nil {
			cl.waiting, cl.hostErr = writeError(err), err
			stack[0] = 0
		}
	})
	_, err := b.Instantiate(ctx)
	return err
}

// wireError is p1.Error: an extkit.Error with its status, which that type leaves out of JSON.
type wireError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

func readError(raw []byte) error {
	var e wireError
	if err := json.Unmarshal(raw, &e); err != nil {
		return err
	}
	return &extkit.Error{Code: e.Code, Message: e.Message, Status: e.Status}
}

func writeError(err error) []byte {
	w := wireError{Code: "internal", Message: err.Error(), Status: 500}
	if e, ok := errors.AsType[*extkit.Error](err); ok {
		w = wireError{Code: e.Code, Message: e.Message, Status: e.Status}
	}
	raw, _ := json.Marshal(w) // strings and an int: only invalid UTF-8 fails
	if raw == nil {
		raw = []byte(`{"code":"internal","message":"the error isn't text","status":500}`)
	}
	return raw
}

// trap says where the component trapped: Blood leaves the function's name in memory.
func trap(m api.Module) string {
	f := m.ExportedFunction("__blood_last_trap_ptr")
	if f == nil || m.IsClosed() {
		return ""
	}
	r, err := f.Call(context.Background())
	if err != nil {
		return ""
	}
	at := uint32(r[0]) // kind, expression, function name, its length
	kind, _ := m.Memory().ReadUint32Le(at)
	ptr, _ := m.Memory().ReadUint32Le(at + 8)
	n, _ := m.Memory().ReadUint32Le(at + 12)
	name, ok := m.Memory().Read(ptr, n)
	if !ok || kind == 0 {
		return ""
	}
	return fmt.Sprintf("trap %d in %s: ", kind, name)
}
