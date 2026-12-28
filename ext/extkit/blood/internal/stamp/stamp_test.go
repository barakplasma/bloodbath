package stamp

import (
	"os"
	"path/filepath"
	"testing"
)

// A change in a package that the component's own depends on, at any distance, makes the component stale.
func TestOfFollowsPaths(t *testing.T) {
	root := t.TempDir()
	write := func(file, text string) {
		t.Helper()
		file = filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	of := func() string {
		t.Helper()
		hash, err := Of(filepath.Join(root, "a"))
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	write("a/package.blood", `deps: [Dep { name: "b", source: .Path { path: "../b" } }]`)
	write("b/package.blood", `deps: [Dep { name: "c", source: .Path { path: "../c" } }, Dep { name: "a", source: .Path { path: "../a" } }]`)
	write("c/c.blood", "one")
	was := of()
	write("c/c_tests.blood", "a test")
	if of() != was {
		t.Error("a test counted")
	}
	write("c/c.blood", "two")
	if of() == was {
		t.Error("a change two packages away didn't count")
	}
}
