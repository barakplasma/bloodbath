package locallink

import (
	"encoding/json"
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

// lock takes the folder's lock; nil when another server has it. Only a lock file made here is handed over: one that was
// there already may be a second name of a file elsewhere.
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
	if held || err != nil {
		if file != nil {
			file.Close()
		}
		return nil, err
	}
	return file, nil
}

// record writes info for commands to read, all at once. Only the lock's holder writes, so the new file has one name.
func (f *folder) record(info *Info) error {
	const tmp = recordName + ".new"
	b, err := json.Marshal(info)
	if err != nil {
		return err
	}
	if err := f.remove(tmp); err != nil { // of a server that crashed
		return err
	}
	file, err := f.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(b)
	err = errors.Join(err, f.handOver(file), file.Close())
	if err == nil {
		err = f.root.Rename(tmp, recordName)
	}
	if err != nil {
		_ = f.remove(tmp)
	}
	return err
}

func (f *folder) remove(name string) error {
	if err := f.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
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

func readRecord(path string) (info Info, err error) {
	f, err := openExisting(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	err = json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&info)
	return info, err
}
