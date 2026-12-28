package deploy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// instDir reads and changes files in an instance folder while the app may be running, and moving its folders around.
// Every change is one name in an open folder that was reached from the top one folder at a time, never through a
// symbolic link, so a link the app makes in between leads it nowhere else. If the app moves the open folder, the change
// goes along with it. A file or folder opened for reading is checked to be the one seen in the open folder above it.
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
		return nil, &ConflictError{rel + " changed meanwhile; try again"}
	}
	return dir, nil
}

// changeError is a failed step on rel as the deploy answers it: a *ConflictError when the app changed its folders
// meanwhile, else the cause, without the server's paths.
func changeError(rel string, err error) error {
	return conflictOr(rel, err, " changed during the deploy; deploy again")
}

// readError is changeError for a step that only reads.
func readError(rel string, err error) error {
	return conflictOr(rel, err, " changed while it was read; try again")
}

func conflictOr(rel string, err error, changed string) error {
	var ce *ConflictError
	if err == nil || errors.As(err, &ce) {
		return err
	}
	rel = orStr(rel, "the app's folder")
	var errno syscall.Errno
	if errors.As(err, &errno) {
		// macOS answers EINVAL to a rename into a folder that's being moved
		moved := false
		for _, target := range []error{fs.ErrNotExist, fs.ErrExist, syscall.ENOTDIR, syscall.EISDIR, syscall.ENOTEMPTY, syscall.ELOOP, syscall.ENXIO, syscall.EOPNOTSUPP, syscall.EINVAL} {
			moved = moved || errors.Is(errno, target)
		}
		if !moved {
			return fmt.Errorf("%s: %w", rel, errno)
		}
	} // else errChanged, or os.Root's own error: a path that leads out of the folder
	return &ConflictError{rel + changed}
}

// size is a file's size, 0 if it isn't there.
func (d *instDir) size(rel string) int64 {
	if fi, err := d.root.Lstat(filepath.FromSlash(rel)); err == nil {
		return fi.Size()
	}
	return 0
}

// maxDepth is how many folders deep a scan or a listing goes: each one on the way down stays open.
const maxDepth = 100

// openSub opens the folder at name in an open folder to read it, if it isn't too deep. rel is its path.
func openSub(in *os.Root, name, rel string) (*os.Root, error) {
	if strings.Count(rel, "/") >= maxDepth {
		return nil, &ConflictError{rel + " is more than " + strconv.Itoa(maxDepth) + " folders deep"}
	}
	return openToRead(in, name, rel)
}

func openToRead(in *os.Root, name, rel string) (*os.Root, error) {
	dir, err := openFolder(in, name, rel, nil)
	return dir, readError(rel, err)
}

// names lists an open folder, sorted. rel is its path.
func names(dir *os.Root, rel string) ([]string, error) {
	f, err := dir.Open(".")
	if err != nil {
		return nil, readError(rel, err)
	}
	defer f.Close()
	list, err := f.Readdirnames(-1)
	slices.Sort(list)
	return list, readError(rel, err)
}

// looksLikeData is fsv1.LooksLikeData for an open folder.
func looksLikeData(dir *os.Root) bool {
	for _, name := range []string{"data.db", "auxiliary.db"} {
		if fi, err := dir.Lstat(name); err != nil || fi.IsDir() {
			return false
		}
	}
	return true
}

var errChanged = errors.New("not what was seen there")

// openSeen opens the regular file at name in an open folder for reading; seen is what Lstat said it is, and rel its
// path for errors. It returns the file as it is once open. It never waits: a named pipe that took the file's place is
// refused.
func openSeen(in *os.Root, name, rel string, seen fs.FileInfo) (*os.File, fs.FileInfo, error) {
	f, err := in.OpenFile(name, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, nil, readError(rel, err)
	}
	opened, err := f.Stat()
	if err == nil && !os.SameFile(seen, opened) {
		err = errChanged
	}
	if err != nil {
		_ = f.Close()
		return nil, nil, readError(rel, err)
	}
	return f, opened, nil
}

// openFile is openSeen, but opens the new file when the app replaced the one that was seen.
func openFile(in *os.Root, name, rel string, seen fs.FileInfo) (*os.File, fs.FileInfo, error) {
	for try := 1; ; try++ {
		f, opened, err := openSeen(in, name, rel, seen)
		var ce *ConflictError
		if err == nil || !errors.As(err, &ce) || try == 5 {
			return f, opened, err
		}
		now, lerr := in.Lstat(name)
		if lerr != nil || !now.Mode().IsRegular() {
			return nil, nil, err
		}
		seen = now
	}
}

// find opens the folder that holds rel ("" is the instance folder), and tells what's at rel's name in it. A path that
// isn't there, or that a link is on, is errNotFound.
func (d *instDir) find(rel string) (in *os.Root, name string, fi fs.FileInfo, err error) {
	in, name, err = d.parent(orStr(rel, "."), nil)
	if err == nil {
		if fi, err = in.Lstat(name); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			err = errChanged
		}
		if err != nil {
			_ = in.Close()
		}
	}
	var ce *ConflictError
	if err = readError(rel, err); errors.As(err, &ce) {
		err = errNotFound
	}
	return in, name, fi, err
}

var errNotFound = errors.New("not found")

// openFile opens the regular file rel for reading; errNotRegular if it's something else.
func (d *instDir) openFile(rel string) (*os.File, fs.FileInfo, error) {
	in, name, fi, err := d.find(rel)
	if err != nil {
		return nil, nil, err
	}
	defer in.Close()
	if !fi.Mode().IsRegular() {
		return nil, fi, errNotRegular
	}
	return openFile(in, name, rel, fi)
}

var errNotRegular = errors.New("not a regular file")

// readFile reads the regular file rel, if it's at most limit bytes.
func (d *instDir) readFile(rel string, limit int64) ([]byte, error) {
	f, fi, err := d.openFile(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi.Size() > limit {
		return nil, errTooBig
	}
	var buf bytes.Buffer
	buf.Grow(int(fi.Size()) + bytes.MinRead)
	if _, err := buf.ReadFrom(io.LimitReader(f, limit+1)); err != nil {
		return nil, err
	}
	if int64(buf.Len()) > limit { // it grew meanwhile
		return nil, errTooBig
	}
	return buf.Bytes(), nil
}

var errTooBig = errors.New("too big")
