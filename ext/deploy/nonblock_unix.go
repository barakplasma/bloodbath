//go:build !windows

package deploy

import "golang.org/x/sys/unix"

// openNonblock has opening a named pipe return at once instead of waiting for a writer.
const openNonblock = unix.O_NONBLOCK
