package fsv1

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// An instance's code: the pb_* folders except pb_data and pb_cache, package.json and the bun lockfiles at the top,
// patches/, and the production node_modules tree at the top. pb_data and pb_cache are never part of it, and nothing in
// this package reaches them.

// RootCodeFiles are the code files at the top of an instance folder.
var RootCodeFiles = []string{"package.json", "bun.lock", "bun.lockb"}

const (
	DataDir        = "pb_data"
	CacheFolder    = "pb_cache" // extensions' disposable files ([FS.CacheDir]; extkit's pb_cache convention)
	NodeModulesDir = "node_modules"
	PatchesDir     = "patches"
	MaxPathLength  = 1024
)

// IsSafeRelativePath: a relative POSIX path with no empty, "." or ".." segments, no backslash or NUL.
func IsSafeRelativePath(p string) bool {
	if p == "" || len(p) > MaxPathLength {
		return false
	}
	if strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// IsGitSegment: .git, .gitignore, ... never belong to the code.
func IsGitSegment(seg string) bool { return strings.HasPrefix(strings.ToLower(seg), ".git") }

// sameName compares a client's name with one that's kept closed as the most forgiving disk would: upper and lower case
// are the same, and so are the name with dots or spaces after it and its streams (Windows).
func sameName(seg, name string) bool {
	seg, _, _ = strings.Cut(seg, ":")
	return strings.EqualFold(strings.TrimRight(seg, ". "), name)
}

func isClosedName(seg string) bool { return sameName(seg, DataDir) || sameName(seg, CacheFolder) }

// isPBCodeFolder: a top-level pb_* name that holds code (every one but pb_data and pb_cache).
func isPBCodeFolder(name string) bool {
	return strings.HasPrefix(name, "pb_") && !isClosedName(name)
}

// IsCodeRoot: a top-level name the code lives under (or is).
func IsCodeRoot(name string) bool {
	return isPBCodeFolder(name) || name == PatchesDir || slices.Contains(RootCodeFiles, name)
}

// IsCodePath reports whether p (relative to the instance folder) belongs to the code: what a deploy may write or
// delete. node_modules counts only at the top.
func IsCodePath(p string) bool {
	if !IsSafeRelativePath(p) {
		return false
	}
	segs := strings.Split(p, "/")
	if slices.ContainsFunc(segs, IsGitSegment) {
		return false
	}
	first := segs[0]
	if first == NodeModulesDir {
		return len(segs) > 1
	}
	if slices.Contains(segs, NodeModulesDir) {
		return false
	}
	if len(segs) == 1 {
		return slices.Contains(RootCodeFiles, first) || isPBCodeFolder(first)
	}
	return isPBCodeFolder(first) || first == PatchesDir
}

// IsReachable reports whether a file API may read or write p: the code, node_modules at the top or inside a code
// folder, and patches/. Never pb_data, pb_cache or .git*. It knows names only: [Resolve] also keeps out of a data folder
// with another name.
func IsReachable(p string) bool {
	if !IsSafeRelativePath(p) {
		return false
	}
	segs := strings.Split(p, "/")
	first := segs[0]
	if isClosedName(first) || slices.ContainsFunc(segs, IsGitSegment) {
		return false
	}
	if first == NodeModulesDir || first == PatchesDir || IsCodePath(p) {
		return true
	}
	return len(segs) > 1 && isPBCodeFolder(first) && slices.Contains(segs, NodeModulesDir)
}

// PathError is a client path Resolve refuses.
type PathError struct{ Path, Reason string }

func (e *PathError) Error() string { return e.Path + ": " + e.Reason }

// ErrUnreachable is the reason for a path outside what [IsReachable] allows.
var ErrUnreachable = errors.New("outside the files you can reach (pb_hooks, pb_migrations, pb_public and other pb_* folders except pb_data and pb_cache, node_modules, package.json, bun.lock(b), patches/)")

// ErrData is the reason for a path in the instance's data folder.
var ErrData = errors.New("in the app's data folder")

// Resolve maps a client path (slash-separated, relative to dir; "" is dir itself) to a file path inside dir. It
// refuses paths [IsReachable] doesn't allow, paths in the data folder (data), paths that cross a symbolic link, and anything that would land outside
// dir. rel is the cleaned path.
func Resolve(dir string, data DataFolder, raw string) (rel, fsPath string, err error) {
	p := strings.Trim(raw, "/")
	if p == "" {
		return "", dir, nil
	}
	if !IsReachable(p) {
		return "", "", &PathError{p, ErrUnreachable.Error()}
	}
	if data.Holds(dir, p) {
		return "", "", &PathError{p, ErrData.Error()}
	}
	fsPath = filepath.Join(dir, filepath.FromSlash(p))
	cur := dir
	for _, seg := range strings.Split(p, "/") {
		cur = filepath.Join(cur, seg)
		st, err := os.Lstat(cur)
		if err != nil {
			break
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return "", "", &PathError{p, "crosses a symbolic link"}
		}
	}
	realRoot, err := filepath.EvalSymlinks(dir)
	if err != nil {
		realRoot = dir
	}
	if realParent, err := filepath.EvalSymlinks(filepath.Dir(fsPath)); err == nil {
		if r, err := filepath.Rel(realRoot, realParent); err != nil || r == ".." || strings.HasPrefix(r, "../") {
			return "", "", &PathError{p, "outside the instance folder"}
		}
	}
	return p, fsPath, nil
}
