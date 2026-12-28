package locallink

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// ProjectDir is the folder next to the data folder that holds the project's remotes.
	ProjectDir = ".pocketbase"
	// FileName is its file for this machine's remotes. It's merged over the committed remotes.json, and git ignores it.
	FileName = "remotes.local.json"
	// Remote names the app in this folder in FileName.
	Remote = "__local__"
)

// linkFile is FileName, with what this package doesn't know left as it is.
type linkFile struct {
	other   map[string]json.RawMessage
	remotes map[string]json.RawMessage
}

// link reads the file's __local__ entry; the zero Info when there is none.
func (l *linkFile) link() (info Info, err error) {
	if raw, ok := l.remotes[Remote]; ok {
		err = json.Unmarshal(raw, &info)
	}
	return info, err
}

func parseLinks(b []byte) (*linkFile, error) {
	l := &linkFile{other: map[string]json.RawMessage{}, remotes: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(b)) == 0 {
		return l, nil
	}
	if err := json.Unmarshal(b, &l.other); err != nil {
		return nil, fmt.Errorf("%s/%s: %w", ProjectDir, FileName, err)
	}
	if raw, ok := l.other["remotes"]; ok {
		if err := json.Unmarshal(raw, &l.remotes); err != nil {
			return nil, fmt.Errorf("%s/%s: %w", ProjectDir, FileName, err)
		}
	}
	return l, nil
}

// project is the ProjectDir next to a data folder, held open like [folder].
type project struct {
	root *os.Root
	give int
	data string // the data folder's name: two of them may share a parent
}

func projectOf(dataDir string) (parent, data string, err error) {
	abs, err := filepath.Abs(dataDir)
	return filepath.Dir(abs), filepath.Base(abs), err
}

func openProject(dataDir string) (*project, error) {
	parent, data, err := projectOf(dataDir)
	if err != nil {
		return nil, err
	}
	up, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer up.Close()
	fi, err := up.Stat(".")
	if err != nil {
		return nil, err
	}
	mkErr := up.Mkdir(ProjectDir, 0o755)
	if mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return nil, mkErr
	}
	if d, err := up.Lstat(ProjectDir); err != nil {
		return nil, err
	} else if !d.IsDir() {
		return nil, fmt.Errorf("%s isn't a folder", filepath.Join(parent, ProjectDir))
	}
	root, err := up.OpenRoot(ProjectDir)
	if err != nil {
		return nil, err
	}
	p := &project{root: root, give: -1, data: data}
	if os.Geteuid() == 0 && owner(fi) != 0 {
		p.give = owner(fi)
	}
	if mkErr == nil && p.give >= 0 {
		self, err := root.Open(".")
		if err == nil {
			err = errors.Join(self.Chown(p.give, -1), self.Close())
		}
		if err != nil {
			root.Close()
			return nil, err
		}
	}
	return p, nil
}

func (p *project) read(name string) ([]byte, error) {
	if fi, err := p.root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s/%s isn't a regular file", ProjectDir, name)
	}
	f, err := p.root.OpenFile(name, os.O_RDONLY|openPlain, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := plain(f); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, maxLinkFile))
}

// write replaces a file all at once.
func (p *project) write(name string, b []byte) error {
	tmp := name + ".new"
	if err := p.root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := p.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if p.give >= 0 {
		err = errors.Join(err, f.Chown(p.give, -1))
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = p.root.Rename(tmp, name)
	}
	if err != nil {
		_ = p.root.Remove(tmp)
	}
	return err
}

// set makes info the __local__ remote; nil removes it, when it's this process's.
func (p *project) set(info *Info) error {
	b, err := p.read(FileName)
	if err != nil {
		return err
	}
	l, err := parseLinks(b)
	if err != nil {
		return err // the user's own file, with a mistake in it: never overwritten
	}
	if info == nil {
		if have, err := l.link(); err != nil || have.PID != os.Getpid() || have.Data != p.data {
			return nil
		}
		delete(l.remotes, Remote)
		if len(l.remotes) == 0 && len(l.other) <= 1 {
			return p.root.Remove(FileName)
		}
	} else {
		if err := p.ignore(); err != nil {
			return err
		}
		mine := *info
		mine.Data = p.data
		if l.remotes[Remote], err = json.Marshal(mine); err != nil {
			return err
		}
	}
	if l.other["remotes"], err = json.Marshal(l.remotes); err != nil {
		return err
	}
	out, err := json.MarshalIndent(l.other, "", "  ")
	if err != nil {
		return err
	}
	return p.write(FileName, append(out, '\n'))
}

// ignore lists FileName in the folder's own .gitignore.
func (p *project) ignore() error {
	const name = ".gitignore"
	b, err := p.read(name)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "/")) == FileName {
			return nil
		}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	return p.write(name, append(b, FileName+"\n"...))
}

const maxLinkFile = 1 << 20

// readLink reads dataDir's __local__ remote; the zero Info when there is none.
func readLink(dataDir string) (Info, error) {
	parent, data, err := projectOf(dataDir)
	if err != nil {
		return Info{}, err
	}
	f, err := openExisting(filepath.Join(parent, ProjectDir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return Info{}, nil
	}
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxLinkFile))
	if err != nil {
		return Info{}, err
	}
	l, err := parseLinks(b)
	if err != nil {
		return Info{}, err
	}
	info, err := l.link()
	if err != nil || info.Data != data {
		return Info{}, err // another data folder's
	}
	return info, nil
}
