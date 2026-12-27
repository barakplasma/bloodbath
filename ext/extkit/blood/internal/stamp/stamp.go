// Package stamp marks a compiled component with the sources it was compiled from, in a WebAssembly custom section, so a
// test can tell a stale one without the Blood toolchain.
package stamp

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const section = "p1.source"

var pathDep = regexp.MustCompile(`\.Path\s*\{\s*path:\s*"([^"]+)"`)

// Of is the hash of the Blood sources, tests left out, of the package in dir and of the packages it reaches by path: the
// guest library, and an extension's own.
func Of(dir string) (string, error) {
	h := sha256.New()
	dirs := []string{filepath.Clean(dir)}
	for i := 0; i < len(dirs); i++ {
		files, err := filepath.Glob(filepath.Join(dirs[i], "*.blood")) // sorted
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", errors.New("no Blood sources in " + dirs[i])
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_tests.blood") {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				return "", err
			}
			raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")) // a Windows checkout
			h.Write([]byte(filepath.Base(f) + "\x00"))
			h.Write(binary.LittleEndian.AppendUint64(nil, uint64(len(raw))))
			h.Write(raw)
			if filepath.Base(f) != "package.blood" {
				continue
			}
			for _, m := range pathDep.FindAllSubmatch(raw, -1) {
				if dep := filepath.Join(dirs[i], string(m[1])); !slices.Contains(dirs, dep) {
					dirs = append(dirs, dep)
				}
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Add appends the section that holds hash to wasm.
func Add(wasm []byte, hash string) []byte {
	body := append([]byte{byte(len(section))}, section+hash...) // under 128 bytes: each length is one byte
	return append(append(wasm, 0, byte(len(body))), body...)
}

// Has reports whether wasm ends in the section that holds hash.
func Has(wasm []byte, hash string) bool { return bytes.HasSuffix(wasm, Add(nil, hash)) }
