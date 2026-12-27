//go:build windows

package deploy

import "golang.org/x/sys/windows"

// diskUsage reports the space available to this user on the volume holding dir, and its size.
func diskUsage(dir string) (free, total int64, ok bool) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, false
	}
	var avail, size, all uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &size, &all); err != nil {
		return 0, 0, false
	}
	return int64(avail), int64(size), true
}
