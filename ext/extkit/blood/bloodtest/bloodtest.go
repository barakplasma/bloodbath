// Package bloodtest checks an extension's Blood components in its Go tests.
package bloodtest

import (
	"testing"

	"pocketone.dev/ext/extkit/blood/internal/stamp"
)

// Fresh fails t unless wasm was compiled from the Blood sources in dir as they are now. It needs no Blood toolchain.
func Fresh(t testing.TB, wasm []byte, dir string) {
	t.Helper()
	hash, err := stamp.Of(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !stamp.Has(wasm, hash) {
		t.Errorf("%s changed since it was compiled: run go generate", dir)
	}
}
