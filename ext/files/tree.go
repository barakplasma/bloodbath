package files

import (
	"container/heap"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"pocketone.dev/ext/extkit"
)

// logsDir is where a multisite host keeps an app's log files, in the app's folder.
const logsDir = "logs"

// tree is an app's folder as files/v1 shows it.
//
// What it reaches is a list of what may be shown, not of what may not: the code folders and files of instance.fs/v1,
// logs, and the data folder. Everything else in the folder is left out, because a single app's folder can be any
// folder on the server, someone's home included.
//
// Of the data folder there are only names and sizes. Neither its files nor the names in closedName can be opened.
//
// A path is walked one folder at a time from an [os.Root], and no symbolic link is followed, not even one that stays
// inside: it could lead to the data folder. What was opened is compared with what was checked, so a file replaced
// by a link in between isn't read.
type tree struct {
	dir  string // the app's folder
	data string // its data folder, usually dir/pb_data

	kept []fs.FileInfo // the databases and secrets, to know them under another name (a hard link)
}

// newTree fails when it can't tell which files those are.
func newTree(dir, data string) (tree, error) {
	t := tree{dir: dir, data: data}
	for _, folder := range []string{data, dir} {
		entries, err := os.ReadDir(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return tree{}, err
		}
		for _, d := range entries {
			if !d.Type().IsRegular() || folder == dir && !closedName(d.Name()) {
				continue
			}
			info, err := os.Lstat(filepath.Join(folder, d.Name()))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return tree{}, err
			}
			t.kept = append(t.kept, info)
		}
	}
	return t, nil
}

// isKept reports whether a file is one of the databases or secrets, whatever it's called.
func (t tree) isKept(info fs.FileInfo) bool {
	return slices.ContainsFunc(t.kept, func(k fs.FileInfo) bool { return os.SameFile(k, info) })
}

func refuse(status int, code, format string, args ...any) error {
	return &extkit.Error{Code: code, Message: fmt.Sprintf(format, args...), Status: status}
}

// as is one of the contract's errors with a message of its own.
func as(e *extkit.Error, format string, args ...any) error {
	return refuse(e.Status, e.Code, format, args...)
}

func notFound(rel string) error { return as(filesv1.ErrNotFound, "There's no %q.", rel) }

func closed(rel string) error {
	return as(filesv1.ErrClosed, "%q can't be opened or downloaded here.", rel)
}

// missing is what to say when rel can't be opened: that it isn't there, unless it's the server that has a problem.
func missing(err error, rel string) error {
	for _, e := range []error{syscall.EMFILE, syscall.ENFILE, syscall.ENOMEM, syscall.EIO} {
		if errors.Is(err, e) {
			return err
		}
	}
	return notFound(rel)
}

// refused reports whether err is an answer about what was asked for, not a problem of the server's.
func refused(err error) bool {
	var e *extkit.Error
	return errors.As(err, &e)
}

// foldPrefix is strings.HasPrefix without regard to case: on macOS and Windows PB_DATA is pb_data.
func foldPrefix(s, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(s), prefix)
}

// isData reports whether a name at the top is the data folder, or looks like a copy of one (pb_data_old).
func (t tree) isData(name string) bool {
	return foldPrefix(name, fsv1.DataDir) || strings.EqualFold(name, filepath.Base(t.data))
}

// isDataCopy reports whether a name in any folder looks like a data folder, or a copy of one.
func isDataCopy(name string) bool { return foldPrefix(name, fsv1.DataDir) }

// closedName: files that hold secrets or the server's configuration, and git's own, wherever they are.
func closedName(name string) bool {
	return foldPrefix(name, ".env") || strings.HasSuffix(strings.ToLower(name), ".env") || foldPrefix(name, ".git") || foldPrefix(name, "pocketone.yaml") || foldPrefix(name, "pocketone.yml")
}

// shown reports whether a name at the top of the app's folder is listed.
func (t tree) shown(name string, folder bool) bool {
	if !folder {
		return slices.Contains(fsv1.RootCodeFiles, name)
	}
	if t.isData(name) || name == logsDir {
		return true
	}
	return !foldPrefix(name, fsv1.CacheFolder) && !slices.Contains(fsv1.RootCodeFiles, name) && fsv1.IsReachable(name+"/x")
}

// opens reports whether the policy lets rel be read. What's on the disk (a link, a folder) is for the walk to check.
func (t tree) opens(rel string) bool {
	if !utf8.ValidString(rel) || !fsv1.IsSafeRelativePath(rel) {
		return false
	}
	segs := strings.Split(rel, "/")
	if t.isData(segs[0]) || foldPrefix(segs[0], fsv1.CacheFolder) || slices.ContainsFunc(segs, closedName) || slices.ContainsFunc(segs, isDataCopy) {
		return false
	}
	return segs[0] == logsDir || slices.Contains(fsv1.RootCodeFiles, rel) || fsv1.IsReachable(segs[0]+"/x")
}

// place is an open folder of the tree.
type place struct {
	*os.Root
	rel       string
	namesOnly bool // in the data folder
}

// child is the path of a name in the folder.
func (p *place) child(name string) string { return path.Join(p.rel, name) }

// openFolder opens a folder to list it: "" is the app's folder. The caller closes it.
func (t tree) openFolder(rel string) (*place, error) {
	if rel == "" {
		root, err := os.OpenRoot(t.dir)
		if err != nil {
			return nil, err
		}
		return &place{Root: root}, nil
	}
	if !utf8.ValidString(rel) || !fsv1.IsSafeRelativePath(rel) {
		return nil, refuse(http.StatusBadRequest, "bad_path", "%q isn't a path in the app's folder.", rel)
	}
	segs := strings.Split(rel, "/")
	if !t.shown(segs[0], true) {
		return nil, notFound(rel)
	}

	var at *place
	if strings.EqualFold(segs[0], filepath.Base(t.data)) {
		// opened by its own path: it may be a link to another disk, which the server's owner chose
		root, err := os.OpenRoot(t.data)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, notFound(rel)
		} else if err != nil {
			return nil, err
		}
		at = &place{Root: root, rel: segs[0], namesOnly: true}
		segs = segs[1:]
	} else {
		root, err := os.OpenRoot(t.dir)
		if err != nil {
			return nil, err
		}
		at = &place{Root: root, namesOnly: t.isData(segs[0])}
	}
	for _, seg := range segs {
		next, err := t.enter(at, seg)
		at.Close()
		if err != nil {
			return nil, err
		}
		at = next
	}
	return at, nil
}

// enter opens a folder in at. It leaves at open.
func (t tree) enter(at *place, name string) (*place, error) {
	rel := at.child(name)
	if !at.namesOnly && closedName(name) {
		return nil, closed(rel)
	}
	info, err := t.lookup(at, name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, refuse(http.StatusBadRequest, "not_a_folder", "%q isn't a folder.", rel)
	}
	root, err := at.OpenRoot(name)
	if err != nil {
		return nil, missing(err, rel)
	}
	now, err := root.Stat(".")
	if err != nil || !os.SameFile(info, now) {
		root.Close()
		return nil, notFound(rel)
	}
	return &place{Root: root, rel: rel, namesOnly: at.namesOnly || isDataCopy(name) || t.sameAsData(now)}, nil
}

// sameAsData reports whether a folder is the data folder, whatever it's called.
func (t tree) sameAsData(info fs.FileInfo) bool {
	data, err := os.Stat(t.data)
	return err == nil && os.SameFile(info, data)
}

// lookup is what a name in at is, without following a link.
//
// Where the file system has other spellings of a name (its case, Windows' short names and streams), only the one in the
// folder's own list counts, so the policy sees the name the file really has.
func (t tree) lookup(at *place, name string) (fs.FileInfo, error) {
	info, err := at.Lstat(name)
	if err != nil {
		return nil, missing(err, at.child(name))
	}
	if at.namesOnly || runtime.GOOS == "linux" && info.Mode().IsDir() && !strings.Contains(name, "~") { // GIT~1 on a Windows disk
		return info, nil
	}
	found := false
	err = eachName(at.Root, func(d fs.DirEntry) bool {
		found = d.Name() == name
		return !found
	})
	if err != nil {
		return nil, missing(err, at.child(name))
	}
	if !found {
		return nil, notFound(at.child(name))
	}
	return info, nil
}

// lookups is lookup for several names in a folder, whose list it reads once.
func (t tree) lookups(at *place, names []string) ([]fs.FileInfo, error) {
	if len(names) == 1 {
		info, err := t.lookup(at, names[0])
		return []fs.FileInfo{info}, err
	}
	left := map[string]bool{}
	for _, name := range names {
		left[name] = true
	}
	err := eachName(at.Root, func(d fs.DirEntry) bool {
		delete(left, d.Name())
		return len(left) > 0
	})
	if err != nil {
		return nil, missing(err, at.rel)
	}
	infos := make([]fs.FileInfo, len(names))
	for i, name := range names {
		if left[name] {
			return nil, notFound(at.child(name))
		}
		if infos[i], err = at.Lstat(name); err != nil {
			return nil, missing(err, at.child(name))
		}
	}
	return infos, nil
}

// eachName calls f with what's in a folder, in the disk's order and a few hundred at a time, until it returns false.
func eachName(root *os.Root, f func(fs.DirEntry) bool) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		names, err := dir.ReadDir(512)
		for _, d := range names {
			if !f(d) {
				return nil
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// openFile opens the file at rel for reading, if the policy and what's on the disk allow it.
func (t tree) openFile(rel string) (*os.File, fs.FileInfo, error) {
	if !t.opens(rel) {
		return nil, nil, closed(rel)
	}
	folder, name := path.Split(rel)
	at, err := t.openFolder(strings.TrimSuffix(folder, "/"))
	if err != nil {
		return nil, nil, err
	}
	defer at.Close()
	info, err := t.lookup(at, name)
	if err != nil {
		return nil, nil, err
	}
	return t.read(at, name, info)
}

// read opens a file that was looked up in at.
func (t tree) read(at *place, name string, info fs.FileInfo) (*os.File, fs.FileInfo, error) {
	rel := at.child(name)
	if at.rel == "" && !slices.Contains(fsv1.RootCodeFiles, name) && !info.IsDir() {
		return nil, nil, notFound(rel) // a file at the top that isn't listed
	}
	if at.namesOnly || !t.opens(rel) || info.Mode()&fs.ModeSymlink != 0 || t.isKept(info) {
		return nil, nil, closed(rel)
	}
	if info.IsDir() {
		return nil, nil, refuse(http.StatusBadRequest, "not_a_file", "%q is a folder.", rel)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, closed(rel)
	}
	f, err := at.OpenFile(name, os.O_RDONLY|noWait, 0)
	if errors.Is(err, fs.ErrPermission) {
		return nil, nil, as(filesv1.ErrClosed, "The server isn't allowed to read %q.", rel)
	}
	if err != nil {
		return nil, nil, missing(err, rel)
	}
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) {
		f.Close()
		return nil, nil, notFound(rel)
	}
	return f, now, nil
}

// position is where a name comes in a list: folders first, then by name.
type position struct {
	folder bool
	name   string
}

func (a position) before(b position) bool {
	if a.folder != b.folder {
		return a.folder
	}
	return a.name < b.name
}

// String is what a list's next has: the name is encoded, as a name on the disk can have bytes that JSON can't.
func (a position) String() string {
	name := base64.RawURLEncoding.EncodeToString([]byte(a.name))
	if a.folder {
		return "d/" + name
	}
	return "f/" + name
}

func parsePosition(s string) (position, bool) {
	kind, name, ok := strings.Cut(s, "/")
	b, err := base64.RawURLEncoding.DecodeString(name)
	return position{folder: kind == "d", name: string(b)}, ok && err == nil && len(b) > 0 && (kind == "d" || kind == "f")
}

// lastFirst is a heap with the position that comes last at its top.
type lastFirst []position

func (h lastFirst) Len() int           { return len(h) }
func (h lastFirst) Less(i, j int) bool { return h[j].before(h[i]) }
func (h lastFirst) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *lastFirst) Push(x any)        { *h = append(*h, x.(position)) }
func (h *lastFirst) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// list returns up to limit of a folder's entries, those that come after a position. The folder may hold any number: it
// is read a few hundred at a time, and only the ones for the answer are kept.
func (t tree) list(rel, after string, limit int) (filesv1.List, error) {
	from, ok := parsePosition(after)
	if after != "" && !ok {
		return filesv1.List{}, refuse(http.StatusBadRequest, "bad_position", "after isn't from an earlier list.")
	}
	at, err := t.openFolder(rel)
	if err != nil {
		return filesv1.List{}, err
	}
	defer at.Close()

	out := filesv1.List{Path: rel, Open: rel != "" && !at.namesOnly && t.opens(rel), Entries: []filesv1.Entry{}}
	first, more := &lastFirst{}, false
	add := func(p position) {
		out.Total++
		if after != "" && !from.before(p) {
			return
		}
		if first.Len() < limit {
			heap.Push(first, p)
			return
		}
		more = true
		if p.before((*first)[0]) {
			(*first)[0] = p
			heap.Fix(first, 0)
		}
	}
	dataName := filepath.Base(t.data)
	if rel == "" {
		if info, err := os.Stat(t.data); err == nil && info.IsDir() {
			add(position{true, dataName}) // listed as a folder even where it's a link
		}
	}
	err = eachName(at.Root, func(d fs.DirEntry) bool {
		if rel != "" {
			add(position{d.IsDir(), d.Name()})
		} else if d.Name() != dataName && (t.shown(d.Name(), d.IsDir()) || d.Type()&fs.ModeSymlink != 0 && t.shown(d.Name(), true)) {
			add(position{d.IsDir(), d.Name()})
		}
		return true
	})
	if err != nil {
		return filesv1.List{}, err
	}

	slices.SortFunc(*first, func(a, b position) int {
		if a.before(b) {
			return -1
		}
		return 1
	})
	for _, p := range *first {
		if e, ok := t.entry(at, p.name); ok {
			out.Entries = append(out.Entries, e)
		}
	}
	if more {
		out.Next = (*first)[first.Len()-1].String()
	}
	return out, nil
}

// entry is what a list says about a name; false when it's gone.
func (t tree) entry(at *place, name string) (filesv1.Entry, bool) {
	var info fs.FileInfo
	var err error
	if at.rel == "" && name == filepath.Base(t.data) {
		info, err = os.Stat(t.data)
	} else {
		info, err = at.Lstat(name)
	}
	if err != nil {
		return filesv1.Entry{}, false
	}
	e := filesv1.Entry{Name: name, Kind: filesv1.KindOther, Modified: info.ModTime().UTC().Truncate(time.Millisecond)}
	rel := at.child(name)
	open := !at.namesOnly && t.opens(rel)
	switch {
	case info.IsDir():
		e.Kind, e.Open = filesv1.KindFolder, open
		e.List = utf8.ValidString(rel) && fsv1.IsSafeRelativePath(rel) && (at.namesOnly || !closedName(name))
	case info.Mode()&fs.ModeSymlink != 0:
		e.Kind = filesv1.KindLink
	case info.Mode().IsRegular():
		e.Kind, e.Size, e.Open = filesv1.KindFile, info.Size(), open && !t.isKept(info)
	}
	return e, true
}
