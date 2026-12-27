//go:build !windows

package deploy

import "syscall"

// diskUsage reports the space available to unprivileged users on the filesystem holding dir, and its size.
func diskUsage(dir string) (free, total int64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), true
}
