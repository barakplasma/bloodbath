// Build compiles a Blood package to the component that extkit/blood runs, <dir>/<name>.wasm. It needs the blood
// command, and is for go generate:
//
//	//go:generate go run pocketone.dev/ext/extkit/blood/build blood/search
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"pocketone.dev/ext/extkit/blood/internal/stamp"
)

// linker, in the environment, is the wasm-ld to run: blood then calls this program as its linker. p1_* have no definition
// until Go gives them, and a flag for that in guest/package.blood would break the packages' native tests.
const linker = "P1_BLOOD_WASM_LD"

func main() {
	if ld := os.Getenv(linker); ld != "" {
		cmd := exec.Command(ld, append(os.Args[1:], "--allow-undefined")...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "blood: "+ld+":", err)
			os.Exit(1)
		}
		return
	}
	for _, dir := range os.Args[1:] {
		if err := build(dir); err != nil {
			fmt.Fprintln(os.Stderr, "blood:", err)
			os.Exit(1)
		}
	}
}

func build(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "package.blood"))
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`(?m)^\s*name:\s*"([^"]+)"`).FindSubmatch(raw)
	if m == nil {
		return errors.New(dir + "/package.blood has no name")
	}
	name := string(m[1])
	hash, err := stamp.Of(dir)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	ld, err := wasmLD()
	if err != nil {
		return err
	}
	cmd := exec.Command("blood", "build", name, "--release", "--emit", "cdylib", "--target", "wasm32-unknown-unknown", "-o", name+".wasm")
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "BLOOD_WASM_LD="+self, linker+"="+ld)
	if err := cmd.Run(); err != nil {
		return err
	}
	out := filepath.Join(dir, name+".wasm")
	wasm, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	return os.WriteFile(out, stamp.Add(wasm, hash), 0o644)
}

// wasmLD is the linker blood would have used: $BLOOD_WASM_LD, or LLVM's on the path.
func wasmLD() (string, error) {
	if ld := os.Getenv("BLOOD_WASM_LD"); ld != "" {
		return ld, nil
	}
	names := []string{"wasm-ld"}
	for v := 24; v >= 16; v-- { // Debian and Ubuntu name it by version
		names = append(names, fmt.Sprintf("wasm-ld-%d", v))
	}
	for _, name := range names {
		if ld, err := exec.LookPath(name); err == nil {
			return ld, nil
		}
	}
	return "", errors.New("wasm-ld not found: install LLVM's lld, or set BLOOD_WASM_LD")
}
