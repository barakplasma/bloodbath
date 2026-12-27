package fsv1

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// DataFolder is an instance's data folder ([FS.DataDir]), which no deploy or file API reaches. It's told by which
// folder it is on disk, not only by its name: an app started with --dir may call it anything, pb_something included,
// and a disk that ignores case opens it under other spellings.
type DataFolder struct {
	path string
	real string      // path without symbolic links
	info fs.FileInfo // nil while the folder isn't there
	err  error
}

// NewDataFolder looks at the data folder at path. Check [DataFolder.Err] before using it.
func NewDataFolder(path string) DataFolder {
	if path == "" {
		return DataFolder{err: errors.New("instance.fs/v1: no data folder")}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return DataFolder{err: err}
	}
	d := DataFolder{path: abs, real: abs}
	if d.info, err = os.Stat(abs); err != nil {
		d.info = nil
		if !missing(err) {
			d.err = err
		}
		return d
	}
	if d.real, err = filepath.EvalSymlinks(abs); err != nil {
		d.err = err
	}
	return d
}

// Err says the data folder is there but can't be looked at, so nothing can be told apart from it. Its other methods
// then answer true for every path; a caller that lists or deletes files stops instead.
func (d DataFolder) Err() error { return d.err }

func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// Is reports whether p, a path on disk, is the data folder.
func (d DataFolder) Is(p string) bool {
	if d.err != nil {
		return true
	}
	if abs, err := filepath.Abs(p); err != nil || strings.EqualFold(abs, d.path) {
		return true
	}
	st, err := os.Stat(p)
	if err != nil {
		return !missing(err)
	}
	return d.info != nil && os.SameFile(st, d.info)
}

// Holds reports whether rel (slash-separated, in the instance folder dir) is a data folder or something in one: the
// instance's own, or another one ([LooksLikeData]).
func (d DataFolder) Holds(dir, rel string) bool { return d.holds(dir, rel, true) }

// HoldsOwn is [DataFolder.Holds] for the instance's own data folder only: a package in node_modules may ship databases.
func (d DataFolder) HoldsOwn(dir, rel string) bool { return d.holds(dir, rel, false) }

func (d DataFolder) holds(dir, rel string, others bool) bool {
	p := dir
	for _, seg := range strings.Split(rel, "/") {
		p = filepath.Join(p, seg)
		if d.Is(p) || others && LooksLikeData(p) {
			return true
		}
	}
	return false
}

// IsUnder reports whether the data folder is p or somewhere below it, so removing p would remove the data.
func (d DataFolder) IsUnder(p string) bool {
	if d.err != nil {
		return true
	}
	st, err := os.Stat(p)
	if err != nil {
		return !missing(err)
	}
	for _, q := range []string{d.path, d.real} {
		for {
			if qs, err := os.Stat(q); err == nil && os.SameFile(st, qs) {
				return true
			}
			up := filepath.Dir(q)
			if up == q {
				break
			}
			q = up
		}
	}
	return false
}

// LooksLikeData reports whether p is a folder with PocketBase's two databases in it: a data folder, whatever its
// name. A project doesn't say which folder its app was started with.
func LooksLikeData(p string) bool {
	for _, name := range []string{"data.db", "auxiliary.db"} {
		if st, err := os.Lstat(filepath.Join(p, name)); err != nil || st.IsDir() {
			return false
		}
	}
	return true
}
