//go:build unix

package deploy

import (
	"os"
	"syscall"
)

// hardLinked reports whether an open file has other names: writing to it would change them too.
func hardLinked(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && s.Nlink > 1
}
