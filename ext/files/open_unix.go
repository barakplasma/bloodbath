//go:build unix

package files

import "syscall"

// noWait: a file swapped for a named pipe since it was looked up doesn't make the open wait for a writer.
const noWait = syscall.O_NONBLOCK
