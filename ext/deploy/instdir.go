package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// instDir changes files in an instance folder while the app may be running, and moving its folders around. Every change
// is one name in an open folder that was reached from the top one folder at a time, never through a symbolic link, so
// a link the app makes in between leads it nowhere else. If the app moves the open folder, the change goes along with it.
type instDir struct{ root *os.Root }

func openInstDir(dir string) (*instDir, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &instDir{root}, nil
}

func (d *instDir) Close() error { return d.root.Close() }

// parent opens the folder that holds rel, and returns rel's name in it. A folder on the way that's missing, or a file
// where one should be, goes to missing (its folder, name and path), which makes it; nil fails with fs.ErrNotExist or a
// *ConflictError.
func (d *instDir) parent(rel string, missing func(in *os.Root, name, rel string, file bool) error) (*os.Root, string, error) {
	segs := strings.Split(rel, "/")
	dir, err := d.root.OpenRoot(".")
	if err != nil {
		return nil, "", err
	}
	for i, name := range segs[:len(segs)-1] {
		next, err := openFolder(dir, name, path.Join(segs[:i+1]...), missing)
		_ = dir.Close()
		if err != nil {
			return nil, "", err
		}
		dir = next
	}
	return dir, segs[len(segs)-1], nil
}

func openFolder(in *os.Root, name, rel string, missing func(in *os.Root, name, rel string, file bool) error) (*os.Root, error) {
	fi, err := in.Lstat(name)
	if missing != nil && (errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir() && fi.Mode()&fs.ModeSymlink == 0) {
		if err := missing(in, name, rel, err == nil); err != nil {
			return nil, err
		}
		fi, err = in.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return nil, &ConflictError{rel + " is a symlink"}
	}
	if !fi.IsDir() {
		return nil, &ConflictError{rel + " is not a folder"}
	}
	// OpenRoot follows a link that stays in the instance folder: make sure it opened the folder seen above. The "/."
	// has it fail on a named pipe instead of waiting for a writer.
	dir, err := in.OpenRoot(name + "/.")
	if err != nil {
		return nil, err
	}
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(fi, opened) {
		_ = dir.Close()
		return nil, &ConflictError{rel + " changed during the deploy"}
	}
	return dir, nil
}

// changeError is a failed step on rel as the deploy answers it: a *ConflictError when the app changed its folders
// meanwhile, else the cause, without the server's paths.
func changeError(rel string, err error) error {
	var ce *ConflictError
	if err == nil || errors.As(err, &ce) {
		return err
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		moved := false
		for _, target := range []error{fs.ErrNotExist, fs.ErrExist, syscall.ENOTDIR, syscall.EISDIR, syscall.ENOTEMPTY, syscall.ELOOP} {
			moved = moved || errors.Is(errno, target)
		}
		if !moved {
			return fmt.Errorf("%s: %w", rel, errno)
		}
	} // else os.Root's own error: a path that leads out of the folder
	return &ConflictError{rel + " changed during the deploy; deploy again"}
}

// size is a file's size, 0 if it isn't there.
func (d *instDir) size(rel string) int64 {
	if fi, err := d.root.Lstat(filepath.FromSlash(rel)); err == nil {
		return fi.Size()
	}
	return 0
}
