# Blood components

Moves an extension from Go to [Blood](https://github.com/anomalyco/blood) one function at a time. A **component** is a
Blood package compiled to WebAssembly and embedded in the Go package that calls it.
[LLM Search](../../llm-search/logic.go) has components that only compute; [Billing](../../billing/logic.go) has one that
runs a transaction and calls Go for its records.

```mermaid
flowchart LR
    pb[PocketBase, in Go] <--> ext[An extension's Go code]
    ext -- "blood.Func: JSON in, JSON or an error out" --> c[Component, in Blood]
    c -- "p1.call: a Go function by name" --> host["blood.Host functions: database, contracts, network"]
    host --> pb
```

WebAssembly rather than a C library, because releases build with `CGO_ENABLED=0`. It runs on every release target, only
people who change a component need Blood installed, and a trap is an error of one call, not a crash of the process.

## Moving a function

1. Make `ext/<name>/blood/<component>/package.blood`, depending on `p1` as the chunker's does, and list the folder in
   [`ext/workspace.blood`](../../workspace.blood).
2. Write the function, with the Blood types that have the same JSON names as the Go structs, and export it:

   ```blood
   @export("go_split") pub fn go_split() needs { p1.Imports } {
       p1.serve<Document, Vec<Piece>> { d => .Ok(split(d)) }
   }
   ```
3. Compile it with `go generate` and call it. Commit the `.wasm`: `go build` embeds it.

   ```go
   //go:generate go run pocketone.dev/ext/extkit/blood/build blood/chunk

   //go:embed blood/chunk/llm_search_chunk.wasm
   var chunkWasm []byte

   var splitDoc = blood.Func[chunkInput, []piece](blood.New("llm-search chunk", chunkWasm), "split")
   ```
4. Move the Go version into a `_test.go` file and compare the two on real and random input. Delete it when the function
   is next meant to change.
5. Add `bloodtest.Fresh` to the tests: it fails when the sources changed after the `.wasm` was compiled, and needs no
   Blood.

What the function still needs from Go, it calls. `extkit.AppFor(ctx, app)` works in these, so they join the caller's
transaction:

```go
c := blood.New("shop", wasm, blood.Host("stock", func(ctx context.Context, item string) (int64, error) { ... }))
```

```blood
let n = p1.call<str, i64>("stock", item)?
```

Move the callee next, and the `Host` function goes away. An `*extkit.Error` keeps its code, message and status both ways,
and a `Host` function's error that the component passes on reaches the Go caller as it was, for `errors.Is`.

Rules worth proving go in a package of their own that calls nothing, as Billing's
[`money`](../../billing/blood/money/money.blood): a [`verify`](../../billing/blood/money/money_tests.blood) model can then
step the functions the app runs, not a copy of them.

## Limits

- **No state between calls.** Overlapping calls run in separate instances, and any instance may be dropped.
- **Cost.** About 15 µs a call and 3 ms for the first one, on a 2.1 GHz Xeon. The chunker takes 1.9 ms for a 50 KB
  document, 4 times as long as in Go. For a tight loop over large data, a native library is faster
  ([LLM Search's ranking](../../llm-search/README.md)), but only in a build with cgo.
- **On 32-bit ARM, s390x and ppc64le** wazero interprets instead of compiling: about 50 times slower than on amd64 and
  arm64.
- **1 GiB of memory a call.** `ctx` ending stops a component, even in a loop.
- **JSON.** Text must be UTF-8; a Go nil slice arrives as an empty list; bytes go as base64 text.
- **Not for** what is a goroutine, a socket or a PocketBase hook: that stays in Go and calls the component.

Compiling needs Blood 0.0.25, Clang and `wasm-ld` (LLVM's lld). `blood test` in `ext/` runs every component's Blood tests.
