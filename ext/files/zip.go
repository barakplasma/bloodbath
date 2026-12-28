package files

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
)

// A ZIP holds at most this much. It's written as it's sent, so neither is kept in memory, but its list of files is.
var (
	maxZIPFiles       = 50_000
	maxZIPBytes int64 = 1 << 30
	maxZIPDepth       = 64 // folders in folders
)

// selection is what was picked to download.
type selection struct {
	paths []string
	zip   bool
	name  string // the download's file name
	files int
	bytes int64
}

// choose checks what was picked: one file is sent as it is, anything else as a ZIP. The whole of it is looked at first,
// so one that's too large is refused before anything is sent.
func (t tree) choose(ctx context.Context, paths []string) (selection, error) {
	if len(paths) == 0 {
		return selection{}, refuse(http.StatusBadRequest, "nothing_picked", "Pick a file or folder to download.")
	}
	if len(paths) > 1000 {
		return selection{}, refuse(http.StatusBadRequest, "too_many", "Pick at most 1,000 files and folders, or the folder they're in.")
	}
	paths = slices.Clone(paths)
	slices.Sort(paths)
	paths = slices.Compact(paths)
	// what's in a picked folder comes with it
	inPicked := func(p string) bool {
		for up := path.Dir(p); up != "." && up != "/"; up = path.Dir(up) {
			if _, ok := slices.BinarySearch(paths, up); ok {
				return true
			}
		}
		return false
	}
	s := selection{}
	for _, p := range paths {
		if !t.opens(p) {
			return selection{}, closed(p)
		}
		if !inPicked(p) {
			s.paths = append(s.paths, p)
		}
	}

	folder := false
	err := t.walk(ctx, s.paths, func(at *place, name string, info fs.FileInfo) error {
		s.files++
		s.bytes += info.Size()
		if s.files > maxZIPFiles || s.bytes > maxZIPBytes {
			return errTooLarge
		}
		return nil
	}, func() { folder = true })
	s.zip = folder || len(s.paths) > 1
	if errors.Is(err, errTooLarge) && s.zip {
		return selection{}, as(filesv1.ErrTooLarge,
			"That's more than %d files or %d MB, the most a ZIP can hold. Pick fewer, or get the app's code with \"pull\".", maxZIPFiles, maxZIPBytes>>20)
	}
	if err != nil && !errors.Is(err, errTooLarge) {
		return selection{}, err
	}
	if s.files == 0 {
		return selection{}, refuse(http.StatusBadRequest, "empty", "There are no files in it that can be downloaded.")
	}
	switch {
	case len(s.paths) > 1:
		s.name = "files.zip"
	case s.zip:
		s.name = path.Base(s.paths[0]) + ".zip"
	default:
		s.name = path.Base(s.paths[0])
	}
	return s, nil
}

var (
	errTooLarge = errors.New("files: too much for a ZIP")
	errTooDeep  = as(filesv1.ErrTooLarge, "There are folders in it more than %d deep, the most a ZIP can hold.", maxZIPDepth)
)

// walk calls file with every file that can be opened at or below the paths. folder is called when a path is one.
// Links, and names the policy closes, are left out. A path that isn't there is an error; what goes missing below one isn't.
func (t tree) walk(ctx context.Context, paths []string, file func(at *place, name string, info fs.FileInfo) error, folder func()) error {
	w := walker{tree: t, ctx: ctx, file: file}
	// what was picked in one folder goes together, so its list is read once
	in := map[string][]string{}
	var folders []string
	for _, p := range paths {
		up, name := path.Split(p)
		if up = strings.TrimSuffix(up, "/"); in[up] == nil {
			folders = append(folders, up)
		}
		in[up] = append(in[up], name)
	}
	for _, up := range folders {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.picked(up, in[up], folder); err != nil {
			return err
		}
	}
	return nil
}

type walker struct {
	tree
	ctx     context.Context
	file    func(at *place, name string, info fs.FileInfo) error
	folders int
}

// picked walks what was picked in the folder up.
func (w *walker) picked(up string, names []string, folder func()) error {
	at, err := w.openFolder(up)
	if err != nil {
		return err
	}
	defer at.Close()
	infos, err := w.lookups(at, names)
	if err != nil {
		return err
	}
	for i, name := range names {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		if !infos[i].IsDir() {
			f, info, err := w.read(at, name, infos[i])
			if err != nil {
				return err
			}
			f.Close()
			if err := w.file(at, name, info); err != nil {
				return err
			}
			continue
		}
		folder()
		if at.rel == "" && !w.shown(name, true) {
			return notFound(name)
		}
		in, err := w.enter(at, name)
		if err != nil {
			return err
		}
		if in.namesOnly {
			in.Close()
			return closed(in.rel)
		}
		err = w.below(in, 1)
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// below walks what's in a folder. Each level keeps the ones above it open, so there's a limit to how deep it goes.
func (w *walker) below(at *place, depth int) error {
	if w.folders++; w.folders > maxZIPFiles {
		return errTooLarge
	}
	if depth > maxZIPDepth {
		return errTooDeep
	}
	var failed error
	err := eachName(at.Root, func(d fs.DirEntry) bool {
		if failed = w.ctx.Err(); failed != nil {
			return false
		}
		name := d.Name()
		if !w.opens(at.child(name)) {
			return true
		}
		info, err := at.Lstat(name)
		if err != nil {
			if err = missing(err, at.child(name)); !refused(err) {
				failed = err
			}
			return failed == nil
		}
		switch {
		case info.IsDir():
			in, err := w.enter(at, name)
			if err != nil {
				if !refused(err) {
					failed = err
				}
				break
			}
			if !in.namesOnly {
				failed = w.below(in, depth+1)
			}
			in.Close()
		case info.Mode().IsRegular() && !w.isKept(info):
			failed = w.file(at, name, info)
		}
		return failed == nil
	})
	if failed != nil {
		return failed
	}
	return err
}

// writeZIP writes the picked files to w as a ZIP, one after the other. After an error the ZIP has no end, so whoever gets
// it sees that it's broken.
func (t tree) writeZIP(ctx context.Context, w io.Writer, s selection) error {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	files, left := 0, maxZIPBytes
	err := t.walk(ctx, s.paths, func(at *place, name string, info fs.FileInfo) error {
		if files++; files > maxZIPFiles {
			return errTooLarge
		}
		f, info, err := t.read(at, name, info)
		if err != nil {
			if refused(err) {
				return nil // it went away, or the server may not read it
			}
			return err
		}
		defer f.Close()
		h := &zip.FileHeader{Name: at.child(name), Method: zip.Deflate, Modified: info.ModTime()}
		h.SetMode(0o644)
		to, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		n, err := io.Copy(to, io.LimitReader(f, left+1))
		if left -= n; err == nil && left < 0 {
			err = errTooLarge
		}
		return err
	}, func() {})
	if err != nil {
		return err
	}
	return z.Close()
}
