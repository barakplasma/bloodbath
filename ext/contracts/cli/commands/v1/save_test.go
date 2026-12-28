package clicmdv1

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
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
	for _, name := range []string{"../a", "/tmp/a", `..\a`, `C:\a`, "c:a", "a/b", ".zshrc", "..", ".", "-rf", "pocketone.yaml", "PocketOne.yml", "a\x1b[2J", "a\nb", "a\u202egpj.exe", "\xff"} {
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
	// a file named with --output is kept when the download fails, and a link to one stays a link
	if err := os.WriteFile("mine", []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken.Body = io.NopCloser(io.MultiReader(strings.NewReader("ha"), failing{}))
	if err := save(&out, broken, "mine"); err == nil {
		t.Error("a broken download")
	}
	if b, _ := os.ReadFile("mine"); string(b) != "mine" {
		t.Errorf("mine has %q", b)
	}
	if err := os.Symlink("mine", "link"); err == nil {
		if err := save(&out, raw("a.zip"), "link"); err != nil {
			t.Error(err)
		}
		b, _ := os.ReadFile("mine")
		if to, err := os.Readlink("link"); string(b) != "new" || err != nil || to != "mine" {
			t.Errorf("%q, link to %q %v", b, to, err)
		}
	}
	if err := os.Chmod("mine", 0o400); err != nil {
		t.Fatal(err)
	}
	if err := save(&out, raw("a.zip"), "mine"); err == nil {
		t.Error("replaced a read-only file")
	}
	if err := save(&out, raw("a.zip"), os.DevNull); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob("*.part"); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("cut") }
