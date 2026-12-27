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
	"strings"
)

const section = "p1.source"

// Of is the hash of the Blood sources, tests left out, of the package in dir and of the guest library.
func Of(dir string) (string, error) {
	guest, err := guest(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, dir := range []string{dir, guest} {
		files, err := filepath.Glob(filepath.Join(dir, "*.blood")) // sorted
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", errors.New("no Blood sources in " + dir)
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

// guest is the guest library's folder: in the Blood workspace dir is in.
func guest(dir string) (string, error) {
	at, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(at, "workspace.blood")); err == nil {
			return filepath.Join(at, "extkit", "blood", "guest"), nil
		}
		up := filepath.Dir(at)
		if up == at {
			return "", errors.New("no workspace.blood above " + dir)
		}
		at = up
	}
}
