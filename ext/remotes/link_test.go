package remotes

import (
	"strings"
	"testing"

	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// link doesn't point a remote at another app unasked: with no terminal it stops, and --yes goes ahead.
func TestLinkAsksBeforeReplacing(t *testing.T) {
	dir := isolate(t)
	_, first := newApp(t)
	_, second := newApp(t)
	link := func(url string, args ...string) error {
		_, err := runCmd(t, dir, append([]string{"link", url, "--token", "pbt_" + strings.Repeat("z", 40)}, args...)...)
		return err // the token is made up, so signing in fails; the remote is saved before that
	}
	at := func(name string) string {
		t.Helper()
		p, err := remoteclient.LoadProject(dir)
		if err != nil {
			t.Fatal(err)
		}
		if p.Remotes[name] == nil {
			return ""
		}
		return p.Remotes[name].URL
	}
	link(first)
	if at("default") != first {
		t.Fatalf("default = %q", at("default"))
	}
	if err := link(second); err == nil || !strings.Contains(err.Error(), "already points at "+first) {
		t.Fatalf("link over another app: %v", err)
	}
	if at("default") != first {
		t.Fatal("link replaced the remote unasked")
	}
	if err := link(first); err != nil && strings.Contains(err.Error(), "already points at") {
		t.Fatalf("linking the same app again: %v", err)
	}
	link(second, "--name", "two")
	if at("two") != second || at("default") != first {
		t.Fatalf("two = %q, default = %q", at("two"), at("default"))
	}
	link(second, "--yes")
	if at("default") != second {
		t.Fatal("--yes didn't replace the remote")
	}
}

func TestReadYes(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "YES\r\n": true, "y": true, "\n": false, "": false, "n\n": false, "yep\n": false} {
		if got := readYes(strings.NewReader(in)); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
	r := strings.NewReader("y\nadmin@example.com\n")
	readYes(r)
	if r.Len() != len("admin@example.com\n") {
		t.Fatal("readYes took more than its line")
	}
}
