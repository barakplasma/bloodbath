//go:build !windows

package locallink

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// tryLock locks f without waiting: exclusive for a server, shared to look whether one holds it. held says another open
// file has a lock in the way. Closing f, or the process ending, drops the lock.
func tryLock(f *os.File, exclusive bool) (held bool, err error) {
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	err = syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	return false, err
}

// openPlain goes with opening a file that should be a plain one: never through a link, and without waiting on a pipe.
const openPlain = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func owner(fi fs.FileInfo) int {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}
