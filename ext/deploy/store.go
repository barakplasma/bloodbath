package deploy

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Store is one instance's deploy storage, in its pb_cache/deploy (instance.fs/v1's CacheDir: never code, so file
// access never sees it, and on the same filesystem, so staged files can be renamed into place). It is only a cache:
// files already in the instance folder count as uploaded (findMissing), so deleting it costs nothing but the
// blobs of content no longer on disk. cache.go says how long each part is kept.
//
//	<root>/uploads/<aa>/<sha256> uploaded files no deploy has used yet
//	<root>/blobs/<aa>/<sha256>   files recent deploys replaced or deleted (so going back to them uploads nothing)
//	<root>/tmp/                  staging and backup dirs for an in-flight deploy
//
// The root node_modules is managed only by deploys that say so (nodeModules: true) or whose manifest has
// node_modules/ paths; a managed node_modules ends up exactly as the manifest describes. Other deploys leave it alone.
type Store struct {
	root, instanceDir string
	dataDir           string // the instance's data folder: never code, whatever its name
	platform          map[string]bool

	limits cacheLimits
	space  *diskSpace

	timerMu sync.Mutex
	timer   *time.Timer // the next sweep of abandoned uploads

	mu        sync.Mutex
	hashCache map[string]hashEntry
}

type hashEntry struct {
	size, mtime int64
	hash        string
}

// MissingBlobsError: files the client must upload first (409 {missing}).
type MissingBlobsError struct{ Missing []string }

func (e *MissingBlobsError) Error() string {
	return fmt.Sprintf("%d file(s) must be uploaded first", len(e.Missing))
}

// ConflictError: the instance folder is in a state a deploy can't change (409).
type ConflictError struct{ msg string }

func (e *ConflictError) Error() string { return e.msg }

// newStore creates the store for one instance. platform paths are code-set paths that aren't the customer's (never
// compared or deleted).
func newStore(root, instanceDir, dataDir string, platform []string) *Store {
	p := map[string]bool{}
	for _, x := range platform {
		p[x] = true
	}
	return &Store{root: root, instanceDir: instanceDir, dataDir: dataDir, platform: p, limits: defaultLimits, space: newDiskSpace(),
		hashCache: map[string]hashEntry{}}
}

func (s *Store) tmpDir() string { return filepath.Join(s.root, "tmp") }

func randHex() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func tmpName(prefix string) string {
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixMilli(), randHex())
}

// putBlob stores an upload (already verified against hash); false if the store had it.
func (s *Store) putBlob(hash string, data []byte) (bool, error) {
	if s.hasBlob(hash) {
		return false, nil
	}
	dest := blobPath(s.uploadsDir(), hash)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false, err
	}
	tmp := dest + "." + randHex() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, os.Rename(tmp, dest)
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return sha256Of(f)
}

func sha256Of(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return copyTo(in, dest)
}

func copyTo(in io.Reader, dest string) error {
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// hashFile describes the regular file at name in the open folder in, with its hash from the cache if its size and time
// are still the same. A file the app replaces meanwhile is looked at again.
func (s *Store) hashFile(in *os.Root, name, rel string, fi fs.FileInfo) (currentFile, error) {
	for try := 1; ; try++ {
		cur, err := s.hashSeen(in, name, rel, fi)
		var ce *ConflictError
		if err == nil || !errors.As(err, &ce) || try == 5 {
			return cur, err
		}
		again, lerr := in.Lstat(name)
		if lerr != nil || !again.Mode().IsRegular() {
			return cur, err
		}
		fi = again
	}
}

func (s *Store) hashSeen(in *os.Root, name, rel string, fi fs.FileInfo) (currentFile, error) {
	cur := currentFile{path: rel, info: fi, size: fi.Size(), mtime: fi.ModTime().UnixNano()}
	s.mu.Lock()
	c, ok := s.hashCache[rel]
	s.mu.Unlock()
	if ok && c.size == cur.size && c.mtime == cur.mtime {
		cur.hash = c.hash
		return cur, nil
	}
	f, err := openSeen(in, name, rel, fi)
	if err != nil {
		return cur, err
	}
	defer f.Close()
	if cur.hash, err = sha256Of(f); err != nil {
		return cur, readError(rel, err)
	}
	s.mu.Lock()
	s.hashCache[rel] = hashEntry{cur.size, cur.mtime, cur.hash}
	s.mu.Unlock()
	return cur, nil
}

type currentFile struct {
	path        string // relative to the instance folder
	info        fs.FileInfo
	size, mtime int64
	hash        string
}

// scan walks the code set in the instance folder. Symlinks in the code set are refused. The root node_modules is
// walked only when withNodeModules is set; there, anything a deploy can't represent (symlinks, .git* entries, special
// files) marks the whole folder for replacement instead of failing. The app may change its folders meanwhile: every read
// goes through instDir, and a folder that changes during the scan is a *ConflictError. So is a file, unless hashFile finds a new one there.
func (s *Store) scan(withNodeModules bool) (files map[string]currentFile, replaceNodeModules bool, err error) {
	files = map[string]currentFile{}
	if _, err := os.Stat(s.instanceDir); err != nil {
		return files, false, nil
	}
	data := fsv1.NewDataFolder(s.dataDir)
	if err := data.Err(); err != nil {
		return nil, false, err
	}
	inst, err := openInstDir(s.instanceDir)
	if err != nil {
		return nil, false, err
	}
	defer inst.Close()
	var walk func(in *os.Root, dir string) error
	sub := func(in *os.Root, name, rel string) error {
		dir, err := openSub(in, name, rel)
		if err != nil {
			return err
		}
		defer dir.Close()
		if !isNodeModulesPath(rel) && looksLikeData(dir) {
			return nil
		}
		return walk(dir, rel)
	}
	walk = func(in *os.Root, dir string) error {
		list, err := names(in, dir)
		if err != nil {
			return err
		}
		for _, name := range list {
			rel := path.Join(dir, name)
			fsPath := filepath.Join(s.instanceDir, filepath.FromSlash(rel))
			inNM := isNodeModulesPath(rel)
			if dir == "" && !fsv1.IsCodeRoot(name) && !(withNodeModules && name == fsv1.NodeModulesDir) {
				continue
			}
			st, err := in.Lstat(name)
			if err != nil {
				return readError(rel, err)
			}
			mode := st.Mode()
			if !mode.IsRegular() && data.Is(fsPath) {
				continue
			}
			add := func() error {
				f, err := s.hashFile(in, name, rel, st)
				if err != nil {
					return err
				}
				files[rel] = f
				return nil
			}
			if inNM {
				switch {
				case mode.IsRegular() && fsv1.IsCodePath(rel):
					if err := add(); err != nil {
						return err
					}
				case mode.IsDir() && fsv1.IsCodePath(rel+"/x"):
					if err := sub(in, name, rel); err != nil {
						return err
					}
				case rel == fsv1.NodeModulesDir && mode.IsRegular():
					// a stray file named node_modules: apply moves it aside when the first package dir is created
				default:
					replaceNodeModules = true
				}
				continue
			}
			if mode&fs.ModeSymlink != 0 {
				if fsv1.IsCodePath(rel) && !fsv1.LooksLikeData(fsPath) {
					return &ConflictError{rel + " is a symlink; remove it and redeploy"}
				}
				continue
			}
			if mode.IsDir() {
				// .git* dirs (and node_modules outside the root) are never walked into
				if fsv1.IsCodePath(rel + "/x") {
					if err := sub(in, name, rel); err != nil {
						return err
					}
				}
				continue
			}
			if !mode.IsRegular() || !fsv1.IsCodePath(rel) || s.platform[rel] {
				continue
			}
			if err := add(); err != nil {
				return err
			}
		}
		return nil
	}
	err = walk(inst.root, "")
	return files, replaceNodeModules, err
}

// checkManifest refuses a manifest that writes into the data folder.
func (s *Store) checkManifest(m Manifest) error {
	data := fsv1.NewDataFolder(s.dataDir)
	if err := data.Err(); err != nil {
		return err
	}
	held := map[string]bool{}
	for p := range m {
		folder := p
		if i := strings.LastIndexByte(p, '/'); i >= 0 {
			folder = p[:i]
		}
		h, ok := held[folder]
		if !ok {
			if isNodeModulesPath(p) {
				h = data.HoldsOwn(s.instanceDir, folder)
			} else {
				h = data.Holds(s.instanceDir, folder)
			}
			held[folder] = h
		}
		if h {
			return &ManifestError{p + " is " + fsv1.ErrData.Error()}
		}
	}
	return nil
}

// managesNodeModules: the client says so, or the manifest ships files in node_modules.
func managesNodeModules(m Manifest, nodeModules bool) bool {
	if nodeModules {
		return true
	}
	for p := range m {
		if isNodeModulesPath(p) {
			return true
		}
	}
	return false
}

type plan struct {
	toWrite, toDelete []string
	unchanged         int
}

// planDeploy: what has to change on disk to make current match the manifest.
func planDeploy(m Manifest, current map[string]currentFile) plan {
	p := plan{toWrite: []string{}, toDelete: []string{}}
	for path, hash := range m {
		if c, ok := current[path]; ok && c.hash == hash {
			p.unchanged++
		} else {
			p.toWrite = append(p.toWrite, path)
		}
	}
	for path := range current {
		if _, ok := m[path]; !ok {
			p.toDelete = append(p.toDelete, path)
		}
	}
	sort.Strings(p.toWrite)
	sort.Strings(p.toDelete)
	return p
}

// Partial makes a commit change only the files it names, for two-way sync: Delete lists code-set paths to remove.
type Partial struct {
	Delete []string
	// Base: what the client last saw on the server for the paths it writes or deletes (hash; "" = absent). A path
	// that changed since fails the commit with *StaleBaseError, so a server edit isn't overwritten unseen.
	Base map[string]string
}

// StaleBaseError: files changed on the server since the client's base (409 {changed}).
type StaleBaseError struct{ Changed []string }

func (e *StaleBaseError) Error() string {
	return fmt.Sprintf("%d file(s) changed on the server since this sync looked: %s", len(e.Changed), strings.Join(first(e.Changed, 5), ", "))
}

// planPartial: write the manifest's files that differ, delete the named paths that exist. When the deploy manages
// node_modules, files there that the manifest doesn't list go too, as in a full deploy.
func planPartial(m Manifest, current map[string]currentFile, del []string, managesNM bool) plan {
	p := plan{toWrite: []string{}, toDelete: []string{}}
	for path, hash := range m {
		if c, ok := current[path]; ok && c.hash == hash {
			p.unchanged++
		} else {
			p.toWrite = append(p.toWrite, path)
		}
	}
	seen := map[string]bool{}
	for _, path := range del {
		if _, inM := m[path]; inM || seen[path] {
			continue
		}
		if _, ok := current[path]; ok {
			seen[path] = true
			p.toDelete = append(p.toDelete, path)
		}
	}
	if managesNM {
		for path := range current {
			if _, ok := m[path]; !ok && isNodeModulesPath(path) && !seen[path] {
				p.toDelete = append(p.toDelete, path)
			}
		}
	}
	sort.Strings(p.toWrite)
	sort.Strings(p.toDelete)
	return p
}

// findMissing: hashes the client must upload (not in the blob store and not anywhere in the current code set).
func (s *Store) findMissing(m Manifest, nodeModules bool) ([]string, error) {
	if err := s.checkManifest(m); err != nil {
		return nil, err
	}
	current, _, err := s.scan(managesNodeModules(m, nodeModules))
	if err != nil {
		return nil, err
	}
	onDisk := map[string]bool{}
	for _, f := range current {
		onDisk[f.hash] = true
	}
	seen := map[string]bool{}
	missing := []string{}
	for _, path := range sortedKeys(m) {
		h := m[path]
		if !onDisk[h] && !seen[h] && !s.hasBlob(h) {
			seen[h] = true
			missing = append(missing, h)
		}
	}
	return missing, nil
}

func sortedKeys(m Manifest) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type staged struct {
	plan               plan
	stagingDir         string
	replaceNodeModules bool
	// displaced: the files on disk this deploy replaces or deletes, by path.
	displaced map[string]currentFile
	// live: the hashes of every file on disk once it's applied.
	live map[string]bool
}

// stage puts every file that must change in a staging dir and verifies its hash. Nothing in the instance folder is
// touched. Returns *MissingBlobsError if a needed file is neither uploaded nor on disk, and *NoSpaceError if the disk
// can't hold the copies. A blob is hard-linked, which takes no space, so a deploy never holds its uploads twice; it's
// copied when the filesystem can't link, or when another staged file already has the link (two deployed files never
// share one inode: writing to one would change the other).
//
// With partial set, only the manifest's files and partial.Delete are touched: files on the server that the manifest
// doesn't list stay (except in node_modules when the deploy manages it, which is always replaced as a whole tree).
func (s *Store) stage(m Manifest, nodeModules bool, partial *Partial) (*staged, error) {
	if err := s.checkManifest(m); err != nil {
		return nil, err
	}
	onDisk, replaceNM, err := s.scan(managesNodeModules(m, nodeModules))
	if err != nil {
		return nil, err
	}
	if partial != nil && len(partial.Base) > 0 {
		var changed []string
		for path, want := range partial.Base {
			if onDisk[path].hash != want {
				changed = append(changed, path)
			}
		}
		if len(changed) > 0 {
			sort.Strings(changed)
			return nil, &StaleBaseError{Changed: changed}
		}
	}
	if replaceNM && fsv1.NewDataFolder(s.dataDir).IsUnder(filepath.Join(s.instanceDir, fsv1.NodeModulesDir)) {
		return nil, &ConflictError{"node_modules holds the app's data folder and can't be replaced"}
	}
	// when node_modules is replaced wholesale, every file in it is written fresh and nothing in it is deleted one by one
	current := onDisk
	if replaceNM {
		current = map[string]currentFile{}
		for rel, f := range onDisk {
			if !isNodeModulesPath(rel) {
				current[rel] = f
			}
		}
	}
	var p plan
	if partial != nil {
		p = planPartial(m, current, partial.Delete, managesNodeModules(m, nodeModules))
	} else {
		p = planDeploy(m, current)
	}
	byHash := map[string]currentFile{}
	for _, f := range onDisk {
		byHash[f.hash] = f
	}
	stagingDir := filepath.Join(s.tmpDir(), tmpName("stage"))
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return nil, err
	}
	fail := func(err error) (*staged, error) {
		_ = os.RemoveAll(stagingDir)
		return nil, err
	}
	missing := map[string]bool{}
	var missingList []string
	addMissing := func(h string) {
		if !missing[h] {
			missing[h] = true
			missingList = append(missingList, h)
		}
	}
	now := time.Now()
	type copyJob struct {
		blob string
		file currentFile // in the instance folder, if blob is ""
		dest string
		size int64
	}
	var copies []copyJob
	var copyBytes int64
	linked := map[string]bool{}
	for _, path := range p.toWrite {
		hash := m[path]
		dest := filepath.Join(stagingDir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fail(err)
		}
		if blob, size, ok := s.findBlob(hash); ok {
			if !linked[hash] && os.Link(blob, dest) == nil {
				linked[hash] = true
				// the blob's time is its upload's or its last deploy's: the deployed file is new now (Last-Modified)
				if err := os.Chtimes(dest, now, now); err != nil {
					return fail(err)
				}
				continue
			}
			copies = append(copies, copyJob{blob: blob, dest: dest, size: size})
			copyBytes += size
		} else if f, ok := byHash[hash]; ok {
			copies = append(copies, copyJob{file: f, dest: dest, size: f.size})
			copyBytes += f.size
		} else {
			addMissing(hash)
		}
	}
	if len(missingList) > 0 {
		return fail(&MissingBlobsError{missingList})
	}
	if copyBytes > 0 {
		done, err := s.makeRoom(copyBytes, copyBytes, func() error { s.trimBlobs(0, hashSet(m)); return nil })
		if err != nil {
			return fail(err)
		}
		defer func() { done(copyBytes) }()
		for _, c := range copies {
			if c.blob != "" {
				err = copyFile(c.blob, c.dest)
			} else {
				err = s.copyCurrent(c.file, c.dest)
			}
			var ce *ConflictError
			if err != nil && !errors.As(err, &ce) { // a file the app changed since the scan is missing, below
				return fail(err)
			}
			done(c.size)
			copyBytes -= c.size
		}
	}
	for _, path := range p.toWrite {
		hash := m[path]
		if h, err := sha256File(filepath.Join(stagingDir, filepath.FromSlash(path))); err != nil || h != hash {
			s.removeBlob(hash) // damaged: the client's next upload replaces it
			addMissing(hash)
		}
	}
	if len(missingList) > 0 {
		return fail(&MissingBlobsError{missingList})
	}
	st := &staged{plan: p, stagingDir: stagingDir, replaceNodeModules: replaceNM, displaced: map[string]currentFile{}, live: hashSet(m)}
	for _, path := range append(slices.Clone(p.toWrite), p.toDelete...) {
		if f, ok := onDisk[path]; ok {
			st.displaced[path] = f
		}
	}
	for path, f := range onDisk {
		if replaceNM && isNodeModulesPath(path) {
			st.displaced[path] = f
		}
		if _, ok := st.displaced[path]; !ok {
			st.live[f.hash] = true
		}
	}
	return st, nil
}

// copyCurrent copies a file of the instance's to dest; a *ConflictError if it isn't the one the scan saw.
func (s *Store) copyCurrent(f currentFile, dest string) error {
	inst, err := openInstDir(s.instanceDir)
	if err != nil {
		return readError(f.path, err)
	}
	defer inst.Close()
	in, err := openSeen(inst.root, filepath.FromSlash(f.path), f.path, f.info)
	if err != nil {
		return err
	}
	defer in.Close()
	return copyTo(in, dest)
}

func hashSet(m Manifest) map[string]bool {
	set := make(map[string]bool, len(m))
	for _, h := range m {
		set[h] = true
	}
	return set
}

type applyResult struct {
	written, deleted   []string
	unchanged          int
	totalBytes         int64
	replacedNodeModule bool
}

// apply renames staged files into the instance folder and moves stale files out. Every displaced file goes to a
// backup dir first, so any failure is rolled back. It takes milliseconds, and the app may run meanwhile: every change
// goes through instDir.
func (s *Store) apply(m Manifest, st *staged) (*applyResult, error) {
	defer os.RemoveAll(st.stagingDir)
	if err := os.MkdirAll(s.instanceDir, 0o755); err != nil {
		return nil, err
	}
	inst, err := openInstDir(s.instanceDir)
	if err != nil {
		return nil, err
	}
	defer inst.Close()
	backupDir := filepath.Join(s.tmpDir(), tmpName("backup"))
	defer os.RemoveAll(backupDir)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, err
	}

	var undo []func() error
	// backups: each displaced path's name in backupDir. They're numbers: a path of the app's could lead through a link
	// it put there.
	backups := map[string]string{}

	remake := func(in *os.Root, name, rel string, file bool) error {
		if file {
			return &ConflictError{rel + " is a file"}
		}
		return in.Mkdir(name, 0o755)
	}
	backUp := func(dir *os.Root, name, rel string) error {
		backup := strconv.Itoa(len(undo))
		to := filepath.Join(backupDir, backup)
		if err := moveOut(dir, name, to); err != nil {
			return err
		}
		backups[rel] = backup
		undo = append(undo, func() error {
			dir, name, err := inst.parent(rel, remake)
			if err != nil {
				return err
			}
			defer dir.Close()
			return moveIn(to, dir, name)
		})
		return nil
	}
	backUpPath := func(rel string) error {
		dir, name, err := inst.parent(rel, nil)
		if err != nil {
			return err
		}
		defer dir.Close()
		return backUp(dir, name, rel)
	}
	mkdir := func(in *os.Root, name, rel string, file bool) error {
		// a file where a directory needs to be: stale (validateManifest forbids file+dir), so back it up
		if file {
			if err := backUp(in, name, rel); err != nil {
				return err
			}
		}
		if err := in.Mkdir(name, 0o755); err != nil {
			return err
		}
		undo = append(undo, func() error {
			if dir, name, err := inst.parent(rel, nil); err == nil {
				_ = dir.Remove(name) // stays if the app put something in it
				_ = dir.Close()
			}
			return nil
		})
		return nil
	}

	pruneEmptyDirs := func(rels []string) {
		dirs := map[string]bool{}
		for _, rel := range rels {
			segs := strings.Split(rel, "/")
			// never remove a top-level dir (pb_hooks etc.)
			for i := len(segs) - 1; i >= 2; i-- {
				dirs[strings.Join(segs[:i], "/")] = true
			}
		}
		list := make([]string, 0, len(dirs))
		for d := range dirs {
			list = append(list, d)
		}
		slices.SortFunc(list, func(a, b string) int { return strings.Count(b, "/") - strings.Count(a, "/") })
		for _, rel := range list {
			dir, name, err := inst.parent(rel, nil)
			if err != nil {
				continue
			}
			// a folder is only removed when it's empty
			if fi, err := dir.Lstat(name); err == nil && fi.IsDir() && dir.Remove(name) == nil {
				undo = append(undo, func() error {
					dir, name, err := inst.parent(rel, remake)
					if err != nil {
						return err
					}
					defer dir.Close()
					if err := dir.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
						return err
					}
					return nil
				})
			}
			_ = dir.Close()
		}
	}

	write := func(rel string) error {
		dir, name, err := inst.parent(rel, mkdir)
		if err != nil {
			return err
		}
		defer dir.Close()
		if fi, err := dir.Lstat(name); err == nil {
			if fi.IsDir() {
				return &ConflictError{rel + " is a directory on the server with files the deploy can't remove"}
			}
			if err := backUp(dir, name, rel); err != nil {
				return err
			}
		}
		src := filepath.Join(st.stagingDir, filepath.FromSlash(rel))
		if err := moveIn(src, dir, name); err != nil {
			return err
		}
		undo = append(undo, func() error {
			dir, name, err := inst.parent(rel, nil)
			if err == nil {
				defer dir.Close()
				err = moveOut(dir, name, src)
			}
			if errors.Is(err, fs.ErrNotExist) { // the app deleted it
				return nil
			}
			return err
		})
		return nil
	}

	run := func() error {
		if st.replaceNodeModules {
			if err := backUpPath(fsv1.NodeModulesDir); err != nil {
				return changeError(fsv1.NodeModulesDir, err)
			}
		}
		for _, rel := range st.plan.toDelete {
			if err := backUpPath(rel); err != nil {
				return changeError(rel, err)
			}
		}
		pruneEmptyDirs(st.plan.toDelete)
		for _, rel := range st.plan.toWrite {
			if err := write(rel); err != nil {
				return changeError(rel, err)
			}
		}
		return nil
	}

	if err := run(); err != nil {
		failed := 0
		for i := len(undo) - 1; i >= 0; i-- {
			if undo[i]() != nil {
				failed++
			}
		}
		if failed > 0 {
			undone := fmt.Sprintf("%d of the deploy's changes couldn't be undone.", failed)
			var ce *ConflictError
			if errors.As(err, &ce) {
				return nil, &ConflictError{ce.msg + ". " + undone}
			}
			return nil, fmt.Errorf("%w. %s", err, undone)
		}
		return nil, err
	}
	s.keepDisplaced(backupDir, backups, st)

	var total int64
	for rel := range m {
		total += inst.size(rel)
	}
	return &applyResult{st.plan.toWrite, st.plan.toDelete, st.plan.unchanged, total, st.replaceNodeModules}, nil
}

// cleanTmp removes staging/backup dirs left by a crash. Safe only when no deploy is in flight for this instance.
func (s *Store) cleanTmp() error { return os.RemoveAll(s.tmpDir()) }
