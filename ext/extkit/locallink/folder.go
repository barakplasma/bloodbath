package locallink

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// folder is a server's .server, held open: everything it does there goes through the open folder, so a user who owns
// the data folder can't point a server that root runs at another place by swapping .server for a link.
type folder struct {
	root *os.Root
	give int // the user its files go to; -1: whoever makes them
}

// openFolder makes .server in dataDir, or checks the one there: a folder of this user, that only this user can open (on
// Windows its permissions are the data folder's).
//
// Root serving a data folder that belongs to someone else (`sudo pocketone serve`, a container) gives .server to that
// user, who could otherwise neither see that a server runs nor serve the folder themselves later.
func openFolder(dataDir string) (_ *folder, err error) {
	data, err := os.OpenRoot(dataDir)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	parent, err := data.Stat(".")
	if err != nil {
		return nil, err
	}
	mkErr := data.Mkdir(DirName, 0o700)
	if mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return nil, mkErr
	}
	dir := filepath.Join(dataDir, DirName)
	if fi, err := data.Lstat(DirName); err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, fmt.Errorf("%s isn't a folder", dir)
	}
	root, err := data.OpenRoot(DirName)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			root.Close()
		}
	}()
	self, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer self.Close()
	fi, err := self.Stat()
	if err != nil {
		return nil, err
	}
	me := os.Geteuid()
	f := &folder{root: root, give: -1}
	if me == 0 && owner(parent) != 0 {
		f.give = owner(parent)
	}
	if uid := owner(fi); uid != me && uid != f.give {
		return nil, fmt.Errorf("%s belongs to another user (id %d)", dir, uid)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		if err := self.Chmod(0o700); err != nil {
			return nil, err
		}
	}
	if mkErr == nil { // one that was there may be another folder of root's, moved here
		err = f.handOver(self)
	}
	return f, err
}

// handOver gives a file or folder this server made to the data folder's owner, when root made it.
func (f *folder) handOver(file *os.File) error {
	if f.give < 0 {
		return nil
	}
	return file.Chown(f.give, -1)
}

func (f *folder) dropID() error { return f.root.RemoveAll(idName) }

// newID replaces the folder's id with one for a server at url. Only the lock's holder may call it.
func (f *folder) newID(url string) (string, error) {
	if err := f.dropID(); err != nil {
		return "", err
	}
	file, err := f.root.OpenFile(idName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	id := rand.Text()
	_, err = file.WriteString(idRecord(id, url))
	return id, errors.Join(err, f.handOver(file), file.Close())
}

// idRecord is what idName holds.
func idRecord(id, url string) string { return id + " " + url }

// readID reads idName in a server's folder; "" when there is none.
func readID(dir string) (string, error) {
	f, err := openExisting(filepath.Join(dir, idName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	return string(b), err
}

// lock takes the folder's lock, and removes the id of whoever had it before; nil when another server has it. Only a lock
// file made here is handed over: one that was there already may be a second name of a file elsewhere.
func (f *folder) lock() (*os.File, error) {
	file, err := f.root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		if fi, lerr := f.root.Lstat(lockName); lerr != nil {
			return nil, lerr
		} else if !fi.Mode().IsRegular() { // os.Root follows a link that stays inside the folder
			return nil, fmt.Errorf("%s in %s isn't a regular file", lockName, DirName)
		}
		file, err = f.root.OpenFile(lockName, os.O_RDWR|openPlain, 0)
	} else if err == nil {
		err = f.handOver(file)
	}
	if err == nil {
		err = plain(file)
	}
	held := false
	if err == nil {
		held, err = tryLock(file, true) // the file is empty and never replaced, so everyone locks the same one
	}
	if !held && err == nil {
		err = f.dropID()
	}
	if held || err != nil {
		if file != nil {
			file.Close()
		}
		return nil, err
	}
	return file, nil
}

// plain refuses anything but a regular file: reading a pipe would wait forever.
func plain(f *os.File) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s isn't a regular file", f.Name())
	}
	return nil
}

// openExisting opens a file of a server's folder for a command.
func openExisting(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|openPlain, 0)
	if err != nil {
		return nil, err
	}
	if err := plain(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
