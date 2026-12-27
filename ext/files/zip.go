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

var errTooLarge = errors.New("files: too much for a ZIP")

// walk calls file with every file that can be opened at or below the paths. folder is called when a path is one.
// Links, and names the policy closes, are left out. A path that isn't there is an error; what goes missing below one isn't.
func (t tree) walk(ctx context.Context, paths []string, file func(at *place, name string, info fs.FileInfo) error, folder func()) error {
	for _, p := range paths {
		up, name := path.Split(p)
		at, err := t.openFolder(strings.TrimSuffix(up, "/"))
		if err != nil {
			return err
		}
		err = func() error {
			defer at.Close()
			info, err := t.lookup(at, name)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				f, info, err := t.read(at, name, info)
				if err != nil {
					return err
				}
				f.Close()
				return file(at, name, info)
			}
			folder()
			if at.rel == "" && !t.shown(name, true) {
				return notFound(p)
			}
			in, err := t.enter(at, name)
			if err != nil {
				return err
			}
			defer in.Close()
			if in.namesOnly {
				return closed(p)
			}
			return t.walkIn(ctx, in, file)
		}()
		if err != nil {
			return err
		}
	}
	return nil
}

func (t tree) walkIn(ctx context.Context, at *place, file func(at *place, name string, info fs.FileInfo) error) error {
	var failed error
	err := eachName(at.Root, func(d fs.DirEntry) bool {
		if failed = ctx.Err(); failed != nil {
			return false
		}
		name := d.Name()
		if !t.opens(at.child(name)) {
			return true
		}
		info, err := at.Lstat(name)
		if err != nil {
			return true
		}
		switch {
		case info.IsDir():
			in, err := t.enter(at, name)
			if err != nil {
				return true
			}
			if !in.namesOnly {
				failed = t.walkIn(ctx, in, file)
			}
			in.Close()
		case info.Mode().IsRegular():
			failed = file(at, name, info)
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
			return nil // it went away, or the server may not read it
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
