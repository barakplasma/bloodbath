package clicmdv1_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/spf13/cobra"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	examplev1 "pocketone.dev/ext/contracts/internal/example/v1"
	_ "pocketone.dev/ext/contracts/litestream/v1"
	_ "pocketone.dev/ext/contracts/mail/feedback/v1" // public raw ops: no commands
	_ "pocketone.dev/ext/contracts/mail/suppression/v1"
	_ "pocketone.dev/ext/contracts/remote/v1"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
)

func TestPathOf(t *testing.T) {
	for _, c := range []struct {
		id       extkit.ContractID
		op, want string
	}{
		{"remote/v1", "status", "remote status"},
		{"litestream/v1", "restore", "remote litestream restore"},
		{"bulkmail/v1", "bulkmail_send", "remote bulkmail send"},
		{"mail.suppression/v1", "check", "remote mail suppression check"},
		{"rehash/v1", "rehash", "remote rehash"},
		{"settings/v1", "get", "remote settings get"},
	} {
		if got := clicmdv1.PathOf(c.id, c.op); got != c.want {
			t.Errorf("PathOf(%s, %s) = %q, want %q", c.id, c.op, got, c.want)
		}
	}
}

// ext is a toy extension.
type ext struct {
	name     string
	decl     extkit.Contracts
	register func(app core.App)
}

func (e *ext) Name() string                { return e.name }
func (e *ext) Contracts() extkit.Contracts { return e.decl }
func (e *ext) Register(app core.App, _ extkit.Config) error {
	e.register(app)
	return nil
}

// commands is an extension that provides cobra commands.
func commands(name string, cmds ...*cobra.Command) *ext {
	return &ext{name: name, decl: extkit.Contracts{Implements: extkit.IDs("cli.commands/v1")},
		register: func(app core.App) { clicmdv1.Provide(app, cmds...) }}
}

type deployer struct{}

func (deployer) Manifest(context.Context, extkit.Auth) (examplev1.Manifest, error) {
	return examplev1.Manifest{Files: []examplev1.File{{Path: "pb_hooks/main.pb.js", Size: 10, Hash: "abc"}}}, nil
}
func (deployer) Upload(_ context.Context, _ extkit.Auth, in examplev1.UploadInput) (examplev1.UploadResult, error) {
	return examplev1.UploadResult{Written: len(in.Files), By: "toy"}, nil
}

func find(root *cobra.Command, path string) *cobra.Command {
	c, rest, err := root.Find(strings.Fields(path))
	if err != nil || len(rest) > 0 || c == root {
		return nil
	}
	return c
}

func newApp(t *testing.T, exts ...extkit.Extension) *tests.TestApp {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if _, err := extkit.Setup(app, exts, nil, nil); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestMountBuildsTheTree(t *testing.T) {
	ran := ""
	rehasher := &ext{name: "rehasher",
		decl: extkit.Contracts{Implements: extkit.IDs("cli.commands/v1")},
		register: func(app core.App) {
			// replace one generated command, add one of its own
			clicmdv1.Contract.Provide(app, clicmdv1.Command{Path: "remote example upload", Short: "custom upload",
				Run: func(*clicmdv1.Ctx, []string) error { ran = "upload"; return nil }})
			clicmdv1.Contract.Provide(app, clicmdv1.Command{Path: "remote rehash", Short: "rehash everything",
				Run: func(*clicmdv1.Ctx, []string) error { ran = "rehash"; return nil }})
		}}
	root := &cobra.Command{Use: "pocketone"}
	whoami := &cobra.Command{Use: "whoami", Short: "hand-written", Run: func(*cobra.Command, []string) {}}
	remote := &cobra.Command{Use: "remote"}
	remote.AddCommand(whoami)
	app := newApp(t, rehasher, commands("remotes", remote))
	clicmdv1.Mount(app, root)

	for _, p := range []string{"remote example manifest", "remote litestream status", "remote litestream restore",
		"remote mail suppression check", "remote status", "remote rehash"} {
		if find(root, p) == nil {
			t.Errorf("no %q", p)
		}
	}
	for _, p := range []string{"remote mail feedback ses", "remote mail suppression unsubscribe-page"} {
		if find(root, p) != nil {
			t.Errorf("%q is for services and browsers, not a command", p)
		}
	}
	if c := find(root, "remote whoami"); c == nil || c.Short != "hand-written" {
		t.Errorf("a generated command replaced a hand-written one: %v", c)
	}
	if c := find(root, "remote example upload"); c == nil || c.Short != "custom upload" {
		t.Fatalf("the provided command should replace the generated one: %v", c)
	}
	if c := find(root, "remote litestream restore"); c == nil || c.Flags().Lookup("at") == nil || c.Flags().Lookup("remote") == nil {
		t.Fatalf("restore to: flags from its input (--at) and --remote: %v", c)
	}
	root.SetArgs([]string{"remote", "rehash"})
	if err := root.Execute(); err != nil || ran != "rehash" {
		t.Fatalf("rehash: %v (ran %q)", err, ran)
	}
}

func serve(t *testing.T, app core.App) *httptest.Server {
	t.Helper()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// A generated command calls the remote's contract, with its flags as the input.
func TestGeneratedCommandCallsTheRemote(t *testing.T) {
	toy := &ext{name: "toy",
		decl:     extkit.Contracts{Implements: extkit.IDs("example/v1")},
		register: func(app core.App) { examplev1.Contract.Provide(app, deployer{}) }}
	app := newApp(t, toy)
	srv := serve(t, app)
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := su.NewAuthToken()
	t.Setenv(remoteclient.EnvVar("TOKEN"), tok)
	t.Chdir(t.TempDir()) // no project: --remote names the URL

	// the developer's process: the remote command and the linked contracts, no providers
	cli := newApp(t, commands("remotes", &cobra.Command{Use: "remote"}))
	run := func(args ...string) (string, error) {
		root := &cobra.Command{Use: "pocketone", SilenceErrors: true}
		clicmdv1.Mount(cli, root)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs(args)
		err := root.Execute()
		return out.String(), err
	}
	out, err := run("remote", "example", "manifest", "--remote", srv.URL)
	if err != nil || !strings.Contains(out, `"pb_hooks/main.pb.js"`) {
		t.Fatalf("manifest: %v\n%s", err, out)
	}
	out, err = run("remote", "example", "upload", "--remote", srv.URL, "--files", `[{"path":"a"},{"path":"b"}]`)
	if err != nil || !strings.Contains(out, `"written": 2`) {
		t.Fatalf("upload: %v\n%s", err, out)
	}
	// a remote without the contract says so
	_, err = run("remote", "litestream", "status", "--remote", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "doesn't offer litestream/v1") {
		t.Fatalf("missing contract: %v", err)
	}
}

// With nothing providing the remote command there are no generated commands.
func TestNoRemoteNoGeneratedCommands(t *testing.T) {
	root := &cobra.Command{Use: "pocketone"}
	clicmdv1.Mount(newApp(t), root)
	for _, c := range root.Commands() {
		if !c.Hidden {
			t.Errorf("%q is listed", c.Name())
		}
	}
}

// A cobra command keeps its subcommands, aliases, help, arguments and flags, and gets no --remote of its own.
func TestProvideCobraCommands(t *testing.T) {
	var got string
	add := &cobra.Command{Use: "add <name>", Aliases: []string{"new"}, Example: "things add x", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			size, _ := c.Flags().GetInt("size")
			got = fmt.Sprintf("%s %d", args[0], size)
			return nil
		}}
	add.Flags().Int("size", 0, "")
	_ = add.MarkFlagRequired("size")
	things := &cobra.Command{Use: "things", Short: "Manages things"}
	db := things.PersistentFlags().String("db", "", "")
	things.AddCommand(add, &cobra.Command{Use: "debug", Hidden: true, Run: func(*cobra.Command, []string) {}})

	root := &cobra.Command{Use: "pocketone", SilenceErrors: true}
	root.SetOut(io.Discard)
	clicmdv1.Mount(newApp(t, commands("things", things)), root)
	if c := find(root, "things"); c == nil || c.Short != "Manages things" || c.Runnable() {
		t.Fatalf("things: %+v", c)
	}
	c := find(root, "things new")
	if c == nil || c.Use != "add <name>" || c.Example != "things add x" || c.Flags().Lookup("remote") != nil {
		t.Fatalf("things add: %+v", c)
	}
	run := func(args ...string) error { root.SetArgs(args); return root.Execute() }
	if err := run("things", "add", "a"); err == nil || !strings.Contains(err.Error(), `"size" not set`) {
		t.Fatalf("a required flag left out: %v", err)
	}
	if err := run("things", "add", "--size", "3"); err == nil {
		t.Fatal("ran without its argument")
	}
	if err := run("things", "add", "a", "--size", "3", "--db", "x"); err != nil || got != "a 3" || *db != "x" {
		t.Fatalf("add: %v, got %q, db %q", err, got, *db)
	}
	if c := find(root, "things debug"); c == nil || !c.Hidden {
		t.Fatalf("a hidden command: %+v", c)
	}
}
