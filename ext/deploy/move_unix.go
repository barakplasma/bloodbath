//go:build !windows

package deploy

import (
	"os"

	"golang.org/x/sys/unix"
)

// moveIn renames src, a path outside the instance folder, to name in the open folder dir, and moveOut the other way.
// os.Root renames only inside itself. Neither follows a link at name, and the folder is the open one wherever its
// path leads by now.
func moveIn(src string, dir *os.Root, name string) error {
	return withFd(dir, func(fd int) error {
		if err := unix.Renameat(unix.AT_FDCWD, src, fd, name); err != nil {
			return &os.LinkError{Op: "renameat", Old: src, New: name, Err: err}
		}
		return nil
	})
}

func moveOut(dir *os.Root, name, dest string) error {
	return withFd(dir, func(fd int) error {
		if err := unix.Renameat(fd, name, unix.AT_FDCWD, dest); err != nil {
			return &os.LinkError{Op: "renameat", Old: name, New: dest, Err: err}
		}
		return nil
	})
}

func withFd(dir *os.Root, fn func(fd int) error) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	return fn(int(f.Fd()))
}
