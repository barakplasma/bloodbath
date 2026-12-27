package clicmdv1

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"pocketone.dev/ext/extkit"
)

func TestSave(t *testing.T) {
	t.Chdir(t.TempDir())
	raw := func(name string) extkit.RawOut {
		return extkit.RawOut{Body: io.NopCloser(strings.NewReader("new")), Name: name}
	}
	var out bytes.Buffer
	if err := save(&out, raw("a.zip"), ""); err != nil || !strings.Contains(out.String(), "a.zip (3 bytes)") {
		t.Fatalf("%v %q", err, out.String())
	}
	if err := save(&out, raw("a.zip"), ""); err == nil {
		t.Error("replaced a file nobody named")
	}
	if err := save(&out, raw("a.zip"), "a.zip"); err != nil {
		t.Errorf("--output replaces: %v", err)
	}
	// the server names the file, so its name can't lead anywhere else
	for _, name := range []string{"../a", "/tmp/a", `..\a`, `C:\a`, "c:a", "a/b", ".zshrc", "..", "."} {
		if err := save(&out, raw(name), ""); err == nil {
			t.Errorf("wrote %q", name)
		}
	}
	out.Reset()
	for name, output := range map[string]string{"a.zip": "-", "": ""} {
		if err := save(&out, raw(name), output); err != nil {
			t.Error(err)
		}
	}
	if out.String() != "newnew" {
		t.Errorf("stdout has %q", out.String())
	}
	broken := extkit.RawOut{Body: io.NopCloser(io.MultiReader(strings.NewReader("ha"), failing{})), Name: "b.zip"}
	if err := save(&out, broken, ""); err == nil {
		t.Error("a broken download")
	}
	if _, err := os.Stat("b.zip"); !errors.Is(err, os.ErrNotExist) {
		t.Error("half a file was left")
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("cut") }
