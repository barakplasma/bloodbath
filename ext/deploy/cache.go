package deploy

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"slices"
	"strings"
	"time"
)

// cacheLimits bound one instance's cache. Files the instance has on disk are never kept a second time.
type cacheLimits struct {
	// blobBytes is how much replaced and deleted content is kept, the oldest dropped first.
	blobBytes int64
	// uploadIdle is how long uploads wait for a deploy to use them, counted from the instance's last upload: a client
	// that is still uploading, or retries a failed deploy, keeps all of them.
	uploadIdle time.Duration
}

var defaultLimits = cacheLimits{blobBytes: 100 << 20, uploadIdle: 30 * time.Minute}

func (s *Store) blobsDir() string   { return filepath.Join(s.root, "blobs") }
func (s *Store) uploadsDir() string { return filepath.Join(s.root, "uploads") }

func blobPath(dir, hash string) string { return filepath.Join(dir, hash[:2], hash) }

// findBlob is where the store has the content, if it does.
func (s *Store) findBlob(hash string) (path string, size int64, ok bool) {
	for _, dir := range []string{s.uploadsDir(), s.blobsDir()} {
		p := blobPath(dir, hash)
		if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() {
			return p, st.Size(), true
		}
	}
	return "", 0, false
}

// hasBlob reports whether the store has the content. A client asked, so an upload's wait starts over.
func (s *Store) hasBlob(hash string) bool {
	p, _, ok := s.findBlob(hash)
	if ok {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
	}
	return ok
}

func (s *Store) removeBlob(hash string) {
	_ = os.Remove(blobPath(s.uploadsDir(), hash))
	_ = os.Remove(blobPath(s.blobsDir(), hash))
}

// putBlobs stores a bundle's files, or none of them if the disk can't hold them: *NoSpaceError. remaining, if larger
// than the bundle, is what the whole deploy still has to upload. makeRoom is called to free space before giving up.
func (s *Store) putBlobs(entries []bundleEntry, remaining int64, makeRoom func() error) (stored int, err error) {
	var fresh []bundleEntry
	var size int64
	for _, e := range entries {
		if !s.hasBlob(e.hash) {
			fresh = append(fresh, e)
			size += int64(len(e.data))
		}
	}
	if len(fresh) == 0 {
		return 0, nil
	}
	done, err := s.makeRoom(size, max(size, remaining), makeRoom)
	if err != nil {
		return 0, err
	}
	defer func() { done(size) }()
	for _, e := range fresh {
		ok, err := s.putBlob(e.hash, e.data)
		if err != nil {
			return stored, err
		}
		if ok {
			stored++
		}
		done(int64(len(e.data)))
		size -= int64(len(e.data))
	}
	return stored, nil
}

// makeRoom reserves space for write bytes now, of total the deploy needs. If there isn't enough, it calls free (which
// drops the instance's replaced files) and tries once more.
func (s *Store) makeRoom(write, total int64, free func() error) (done func(int64), err error) {
	done, err = s.space.reserve(s.root, write, total)
	var ns *NoSpaceError
	if !errors.As(err, &ns) {
		return done, err
	}
	if err := free(); err != nil {
		return nil, err
	}
	return s.space.reserve(s.root, write, total)
}

// keepDisplaced moves the files a deploy replaced or deleted from its backup dir (backups: each path's name there) into
// the blob store, smallest first, as many as the limit allows. It only renames, so it's quick and takes no space.
func (s *Store) keepDisplaced(backupDir string, backups map[string]string, st *staged) {
	// a replaced node_modules is there as the app left it, links included
	backup, err := openInstDir(backupDir)
	if err != nil {
		return
	}
	defer backup.Close()
	type file struct {
		rel string
		currentFile
	}
	files := make([]file, 0, len(st.displaced))
	for rel, f := range st.displaced {
		if !st.live[f.hash] {
			files = append(files, file{rel, f})
		}
	}
	slices.SortFunc(files, func(a, b file) int {
		return cmp.Or(cmp.Compare(a.size, b.size), cmp.Compare(a.rel, b.rel))
	})
	now := time.Now()
	var kept int64
	for _, f := range files {
		if kept+f.size > s.limits.blobBytes {
			return
		}
		at, ok := backups[f.rel]
		if !ok { // in the replaced node_modules
			at = backups[fsv1.NodeModulesDir] + strings.TrimPrefix(f.rel, fsv1.NodeModulesDir)
		}
		if s.keepFile(backup, at, f.currentFile, now) {
			kept += f.size
		}
	}
}

func (s *Store) keepFile(backup *instDir, at string, f currentFile, now time.Time) bool {
	dir, name, err := backup.parent(at, nil)
	if err != nil {
		return false
	}
	defer dir.Close()
	dest := blobPath(s.blobsDir(), f.hash)
	if os.MkdirAll(filepath.Dir(dest), 0o755) != nil {
		return false
	}
	// checked only once it's out of the backup dir: the app may still have a folder of a replaced node_modules open
	tmp := dest + ".tmp"
	if moveOut(dir, name, tmp) != nil {
		return false
	}
	// changed since it was hashed: not the content its hash names
	if fi, err := os.Lstat(tmp); err != nil || !fi.Mode().IsRegular() || fi.Size() != f.size || fi.ModTime().UnixNano() != f.mtime {
		_ = os.RemoveAll(tmp)
		return false
	}
	return os.Chmod(tmp, 0o644) == nil && os.Chtimes(tmp, now, now) == nil && os.Rename(tmp, dest) == nil
}

type cachedFile struct {
	path, name string
	size       int64
	mtime      time.Time
}

// cached lists the files in one of the store's blob folders.
func cached(dir string) []cachedFile {
	var out []cachedFile
	prefixes, _ := os.ReadDir(dir)
	for _, p := range prefixes {
		names, _ := os.ReadDir(filepath.Join(dir, p.Name()))
		for _, n := range names {
			if fi, err := n.Info(); err == nil {
				out = append(out, cachedFile{filepath.Join(dir, p.Name(), n.Name()), n.Name(), fi.Size(), fi.ModTime()})
			}
		}
	}
	return out
}

// trimBlobs drops the oldest replaced files until they fit in limit bytes, leaving those in keep.
func (s *Store) trimBlobs(limit int64, keep map[string]bool) {
	files := cached(s.blobsDir())
	var total int64
	for _, f := range files {
		total += f.size
	}
	slices.SortFunc(files, func(a, b cachedFile) int { return a.mtime.Compare(b.mtime) })
	for _, f := range files {
		if total <= limit {
			return
		}
		if !keep[f.name] && os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// sweep brings the cache within its limits and reports whether uploads are left waiting. live, set after a deploy that
// succeeded, names the content now on disk: the store's copies of it go. Hold the instance's lock.
func (s *Store) sweep(live map[string]bool) (waiting bool) {
	// PocketOne up to deploy 0.2.3 kept the last deploys' manifests and a copy of every file in them
	_ = os.RemoveAll(filepath.Join(s.root, "manifests"))
	for _, f := range cached(s.blobsDir()) {
		if live[f.name] || strings.HasSuffix(f.name, ".tmp") {
			_ = os.RemoveAll(f.path)
		}
	}
	s.trimBlobs(s.limits.blobBytes, nil)

	var uploads []cachedFile
	var last time.Time
	for _, f := range cached(s.uploadsDir()) {
		if live[f.name] {
			_ = os.Remove(f.path)
			continue
		}
		uploads = append(uploads, f)
		if f.mtime.After(last) {
			last = f.mtime
		}
	}
	if len(uploads) == 0 {
		return false
	}
	if time.Since(last) < s.limits.uploadIdle {
		return true
	}
	for _, f := range uploads {
		_ = os.Remove(f.path)
	}
	return false
}

// schedule runs fn once, uploadIdle from now, instead of any run scheduled before.
func (s *Store) schedule(fn func()) {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.limits.uploadIdle, fn)
}
