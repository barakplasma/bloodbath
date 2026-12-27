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
	"encoding/json/v2"
	"errors"
	"fmt"
	"runtime"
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
	idle []api.Module
}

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
		input, err := json.Marshal(in)
		if err != nil {
			return out, fmt.Errorf("blood: %s.%s: %w", c.name, name, err)
		}
		answer, err := c.call(ctx, name, input)
		if err != nil {
			return out, err
		}
		if err := json.Unmarshal(answer, &out); err != nil {
			return out, fmt.Errorf("blood: %s.%s: %w", c.name, name, err)
		}
		return out, nil
	}
}

// call is one call in progress, in its context.
type call struct {
	waiting []byte // what the component takes next
	answer  []byte
	err     error
	replied bool
	hostErr error // the last one a Go function gave the component
}

type callKey struct{}

func (c *Component) call(ctx context.Context, name string, input []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.start(); err != nil {
		return nil, fmt.Errorf("blood: %s: %w", c.name, err)
	}
	m, err := c.instance(ctx)
	if err != nil {
		return nil, fmt.Errorf("blood: %s: %w", c.name, err)
	}
	f := m.ExportedFunction("go_" + name)
	if f == nil {
		c.release(m)
		return nil, fmt.Errorf("blood: %s exports no go_%s", c.name, name)
	}
	cl := &call{waiting: input}
	if _, err := f.Call(context.WithValue(ctx, callKey{}, cl)); err != nil {
		why := trap(m) // before Close, which frees the memory it reads
		_ = m.Close(context.WithoutCancel(ctx))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("blood: %s.%s: %s%w", c.name, name, why, err)
	}
	c.release(m)
	if !cl.replied {
		return nil, fmt.Errorf("blood: %s.%s didn't reply", c.name, name)
	}
	return cl.answer, cl.err
}

// instance is an idle instance, or a new one.
func (c *Component) instance(ctx context.Context) (api.Module, error) {
	c.mu.Lock()
	if n := len(c.idle); n > 0 {
		m := c.idle[n-1]
		c.idle = c.idle[:n-1]
		c.mu.Unlock()
		return m, nil
	}
	c.mu.Unlock()
	return c.rt.InstantiateModule(ctx, c.mod, wazero.NewModuleConfig().WithName("").WithStartFunctions("__wasm_call_ctors"))
}

func (c *Component) release(m api.Module) {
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
	bytes := func(m api.Module, ptr, n uint32) []byte {
		b, ok := m.Memory().Read(ptr, n)
		if !ok {
			panic("a buffer outside the component's memory")
		}
		return b
	}
	_, err := c.rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(func(ctx context.Context) uint32 {
		return uint32(len(of(ctx).waiting))
	}).Export("p1_size").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, ptr, n uint32) {
		cl := of(ctx)
		copy(bytes(m, ptr, n), cl.waiting)
		cl.waiting = nil
	}).Export("p1_take").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, ok, ptr, n uint32) {
		cl := of(ctx)
		cl.replied, cl.answer = true, append([]byte(nil), bytes(m, ptr, n)...)
		if ok == 0 {
			cl.err = readError(cl.answer)
			if cl.hostErr != nil && string(writeError(cl.err)) == string(writeError(cl.hostErr)) {
				cl.err = cl.hostErr // passed on: the caller gets the error itself, for errors.Is
			}
		}
	}).Export("p1_reply").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, namePtr, nameLen, ptr, n uint32) uint32 {
		name := string(bytes(m, namePtr, nameLen))
		out, err := any(nil), error(fmt.Errorf("%s was given no Go function %q", c.name, name))
		if run := c.host[name]; run != nil {
			out, err = run(ctx, append([]byte(nil), bytes(m, ptr, n)...))
		}
		cl := of(ctx)
		if err == nil {
			cl.waiting, err = json.Marshal(out)
		}
		if err != nil {
			cl.waiting, cl.hostErr = writeError(err), err
			return 0
		}
		return 1
	}).Export("p1_call").
		Instantiate(ctx)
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
