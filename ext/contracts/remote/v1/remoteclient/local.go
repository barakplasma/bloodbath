package remoteclient

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
	"pocketone.dev/ext/extkit/locallink"
)

// LocalName is the remote for the app in this folder. `serve` links it; no other remote can have the name.
const LocalName = locallink.Remote

// LocalRemote is the app that uses dataDir, serving at url. started: a command started it for itself.
func LocalRemote(dataDir, url string, started bool) *Remote {
	return &Remote{Name: LocalName, URL: url, local: localKey(dataDir), started: started}
}

func localKey(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return "local:" + abs
}

// Key is what the remote's login is saved under.
func (r *Remote) Key() string {
	if r.local != "" {
		return r.local
	}
	return r.URL
}

// Started reports whether a command started the app in this folder for itself, so it stops when the command ends.
func (r *Remote) Started() bool { return r.started }

// Where is the remote's URL for people: a server a command started for itself has none worth showing.
func (r *Remote) Where() string {
	if r.started {
		return "not running, started for this command"
	}
	return r.URL
}

// Title is the remote in a sentence.
func (r *Remote) Title() string {
	if r.local != "" {
		return "the app in this folder"
	}
	return r.URL
}

// keepEndpoint is what a login saves of an OAuth endpoint: for the app in this folder only its path, as the port can
// change. endpoint is the reverse.
func (c *Client) keepEndpoint(endpoint string) string {
	if c.Remote.local != "" {
		if u, err := url.Parse(endpoint); err == nil {
			return u.Path
		}
	}
	return endpoint
}

func (c *Client) endpoint(kept string) string {
	if c.Remote.local != "" && strings.HasPrefix(kept, "/") {
		return c.URL(kept)
	}
	return kept
}

// IsTerminal reports whether r is a terminal someone can answer in.
func IsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// ReadYes reads one line, a byte at a time so what reads r next gets the rest, and reports whether it's a yes.
func ReadYes(r io.Reader) bool {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n > 0 && b[0] != '\n' {
			line = append(line, b[0])
		}
		if err != nil || (n > 0 && b[0] == '\n') {
			break
		}
	}
	switch strings.ToLower(strings.TrimSpace(string(line))) {
	case "y", "yes":
		return true
	}
	return false
}

// AskIn lets a sign-in ask its questions on in, when that's a terminal, and write to out.
func (o LoginOptions) AskIn(in io.Reader, out io.Writer) LoginOptions {
	o.Out = out
	if !IsTerminal(in) {
		return o
	}
	fd := int(in.(*os.File).Fd())
	o.Prompt = in
	o.Password = func(prompt string) (string, error) {
		fmt.Fprint(out, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		return string(b), err
	}
	return o
}
