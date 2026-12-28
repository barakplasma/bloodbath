package modetest

import "testing"

// A process gets several addresses before it listens on any, so no two may be the same.
func TestFreeAddrOnce(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		addr := FreeAddr(t)
		if seen[addr] {
			t.Fatalf("%s twice", addr)
		}
		seen[addr] = true
	}
}
