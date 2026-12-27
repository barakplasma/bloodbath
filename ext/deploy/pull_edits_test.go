package deploy

import (
	"bytes"
	"context"
	"errors"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	"reflect"
	"strings"
	"testing"

	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// A pull that would overwrite an edit made here writes nothing and lists the files; --force overwrites them. A file as
// the last pull left it is no edit, whatever changed on the server.
func TestPullStopsOnLocalEdits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		missing []string // what an older server doesn't have
	}{
		{"tree", nil},
		{"file by file", []string{"/tree", "/files/bundle"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newAPIFixture(t)
			f.put("pb_hooks/a.pb.js", "a v1")
			f.put("pb_hooks/b.pb.js", "b v1")
			c, _ := countingClient(t, f, tc.missing...)
			dir := t.TempDir()
			local := func(rel string) string {
				b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
				return string(b)
			}
			if _, err := Pull(ctx, c, PullOptions{Dir: dir}); err != nil {
				t.Fatal(err)
			}

			f.put("pb_hooks/b.pb.js", "b v2")
			if err := os.WriteFile(filepath.Join(dir, "pb_hooks", "a.pb.js"), []byte("my edit"), 0o644); err != nil {
				t.Fatal(err)
			}
			want := []string{"pb_hooks/a.pb.js"}
			if tc.missing != nil {
				want = append(want, "pb_hooks/b.pb.js") // no record of the last pull there
			}
			_, err := Pull(ctx, c, PullOptions{Dir: dir})
			var le *LocalEditsError
			if !errors.As(err, &le) || !reflect.DeepEqual(le.Paths, want) {
				t.Fatalf("pull over an edit: %v, want %v", err, want)
			}
			if a, b := local("pb_hooks/a.pb.js"), local("pb_hooks/b.pb.js"); a != "my edit" || b != "b v1" {
				t.Fatalf("a stopped pull wrote files: a=%q b=%q", a, b)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, syncStateDir, "pull-*")); len(left) > 0 {
				t.Fatalf("left behind: %v", left)
			}

			// the edited file isn't in the way of the others
			if tc.missing == nil {
				if _, err := Pull(ctx, c, PullOptions{Dir: dir, Paths: []string{"pb_hooks/b.pb.js"}}); err != nil || local("pb_hooks/b.pb.js") != "b v2" {
					t.Fatalf("pulling the other file: %v, b=%q", err, local("pb_hooks/b.pb.js"))
				}
			}
			// overlapping paths, forced
			if n, err := Pull(ctx, c, PullOptions{Dir: dir, Force: true, Paths: []string{"pb_hooks", "pb_hooks/a.pb.js"}}); err != nil || n != 2 {
				t.Fatalf("forced pull: %d %v", n, err)
			}
			if a, b := local("pb_hooks/a.pb.js"), local("pb_hooks/b.pb.js"); a != "a v1" || b != "b v2" {
				t.Fatalf("forced pull: a=%q b=%q", a, b)
			}
		})
	}
}

// With no record of the remote (a fresh checkout), a file that differs may be an edit; one that's the same isn't.
func TestPullIntoAFreshCheckout(t *testing.T) {
	f := newAPIFixture(t)
	f.put("pb_hooks/same.pb.js", "same")
	f.put("pb_hooks/other.pb.js", "theirs")
	c, _ := countingClient(t, f)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pb_hooks"), 0o755)
	os.WriteFile(filepath.Join(dir, "pb_hooks", "same.pb.js"), []byte("same"), 0o644)
	os.WriteFile(filepath.Join(dir, "pb_hooks", "other.pb.js"), []byte("mine"), 0o644)

	var lines []string
	log := func(l string) { lines = append(lines, l) }
	if n, err := Pull(context.Background(), c, PullOptions{Dir: dir, DryRun: true, Log: log}); err != nil || n != 2 {
		t.Fatalf("dry run: %d %v", n, err)
	}
	if want := []string{"   pb_hooks/other.pb.js (differs here: needs --force)", "   pb_hooks/same.pb.js"}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("dry run: %q", lines)
	}
	_, err := Pull(context.Background(), c, PullOptions{Dir: dir})
	var le *LocalEditsError
	if !errors.As(err, &le) || !reflect.DeepEqual(le.Paths, []string{"pb_hooks/other.pb.js"}) {
		t.Fatalf("pull: %v", err)
	}
}

func TestPullArgs(t *testing.T) {
	root := t.TempDir()
	p, err := remoteclient.LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Add("prod", "https://prod.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, remote, paths string }{
		{"", "", ""},
		{"prod", "prod", ""},
		{"prod pb_hooks", "prod", "pb_hooks"},
		{"pb_hooks pb_public/index.html", "", "pb_hooks pb_public/index.html"},
		{"pb_public/", "", "pb_public/"},
		{"package.json", "", "package.json"},
		{"https://other.example.com pb_hooks", "https://other.example.com", "pb_hooks"},
		{"prdo pb_hooks", "prdo", "pb_hooks"}, // a typo: never a path on the default remote
	} {
		remote, paths, err := pullArgs(root, strings.Fields(tc.args))
		if err != nil || remote != tc.remote || strings.Join(paths, " ") != tc.paths {
			t.Errorf("pull %s: remote %q, paths %q, %v", tc.args, remote, paths, err)
		}
	}
}

// The commands say which app they're about to talk to before they talk to it.
func TestCommandsPrintTheirTarget(t *testing.T) {
	r := newP1Remote(t)
	t.Setenv("P1_CONFIG_DIR", t.TempDir())
	t.Setenv("P1_TOKEN", r.token(t, "_superusers", "test@example.com", ScopeDeploy, "remote", "remote:read"))
	t.Chdir(t.TempDir())
	var target bytes.Buffer
	old := remoteclient.TargetOut
	remoteclient.TargetOut = &target
	t.Cleanup(func() { remoteclient.TargetOut = old })

	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	clicmdv1.Provide(app, Commands()...)
	c := &cobra.Command{Use: "pocketone", SilenceErrors: true}
	clicmdv1.Mount(app, c)
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetArgs([]string{"restart", "--remote=" + r.url})
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	if got, want := target.String(), "→ "+r.url+" (P1_TOKEN)\n"; got != want {
		t.Fatalf("target = %q, want %q", got, want)
	}
	if strings.Contains(out.String(), "→") {
		t.Fatalf("the target went to stdout: %s", out.String())
	}
}

// Naming the app in this folder never falls back to the default remote.
func TestLocalIsNoDeployTarget(t *testing.T) {
	t.Setenv("P1_CONFIG_DIR", t.TempDir())
	t.Setenv("P1_TOKEN", "x")
	t.Chdir(t.TempDir())
	p, err := remoteclient.LoadProject(".")
	if err != nil {
		t.Fatal(err)
	}
	p.Add("prod", "http://127.0.0.1:1")
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	clicmdv1.Provide(app, Commands()...)
	for _, name := range []string{"deploy", "pull", "dev"} {
		for _, arg := range []string{"--remote=__local__", "__local__"} {
			if name == "pull" && arg == "__local__" {
				continue // a path there
			}
			c := &cobra.Command{Use: "pocketone", SilenceErrors: true}
			clicmdv1.Mount(app, c)
			c.SetArgs([]string{name, arg})
			if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "__local__") {
				t.Errorf("%s %s: %v", name, arg, err)
			}
		}
	}
}
