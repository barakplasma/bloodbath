package clicmdv1_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	examplev1 "pocketone.dev/ext/contracts/internal/example/v1"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/locallink"
)

// whoDeployer answers with who called, and tries to restart the app.
type whoDeployer struct {
	deployer
	app core.App
}

func (d whoDeployer) Upload(_ context.Context, a extkit.Auth, in examplev1.UploadInput) (examplev1.UploadResult, error) {
	if err := d.app.Restart(); err != nil {
		return examplev1.UploadResult{}, err
	}
	by := a.Email
	if extkit.OneCommand(d.app) {
		by += " (one command)"
		time.Sleep(20 * time.Millisecond)
		if d.app.Cron().HasStarted() {
			by += " with cron"
		}
	}
	return examplev1.UploadResult{Written: len(in.Files), By: by}, nil
}

// folderApp is the app of a folder, as each `pocketone` process there has its own.
func folderApp(t *testing.T, dir string) core.App {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(dir, "pb_data")})
	toy := &ext{name: "toy", decl: extkit.Contracts{Implements: extkit.IDs("example/v1")},
		register: func(app core.App) { examplev1.Contract.Provide(app, whoDeployer{app: app}) }}
	if _, err := extkit.Setup(app, []extkit.Extension{toy, commands("remotes", &cobra.Command{Use: "link"})}, nil, nil); err != nil {
		t.Fatal(err)
	}
	locallink.Announce(app)
	return app
}

func runIn(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "pocketone", SilenceErrors: true}
	app := folderApp(t, dir)
	app.Cron().SetInterval(time.Millisecond) // it reports itself started only at the next interval
	clicmdv1.Mount(app, root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

// A command without --remote uses the server running in the folder, or starts the app for itself. Either way the
// operation sees who signed in.
func TestCommandOnTheAppInThisFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("P1_CONFIG_DIR", t.TempDir())
	t.Setenv("P1_TOKEN", "another-apps-token")
	t.Chdir(dir)
	upload := []string{"example", "upload", "--files", `[{"path":"a"}]`}
	wantErr := func(want string, args ...string) {
		t.Helper()
		if out, err := runIn(t, dir, args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: %v, want %q\n%s", args, err, want, out)
		}
	}
	wantErr("no app in this folder", upload...)
	if _, err := os.Stat(filepath.Join(dir, "pb_data")); !os.IsNotExist(err) {
		t.Fatal("a command made an app")
	}

	app := folderApp(t, dir)
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	wantErr("no superuser yet", upload...)
	col, _ := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	su := core.NewRecord(col)
	su.SetEmail("ann@example.com")
	su.SetPassword("password1234")
	if err := app.Save(su); err != nil {
		t.Fatal(err)
	}
	wantErr("pocketone login", upload...)

	tok, _ := su.NewAuthToken()
	cred := &remoteclient.Credential{Token: tok, Via: "jwt", Email: "ann@example.com"}
	if err := remoteclient.SaveLogin(&remoteclient.Client{Remote: remoteclient.LocalRemote(app.DataDir(), "http://127.0.0.1:1", false)}, &remoteclient.LoginResult{Credential: cred}); err != nil {
		t.Fatal(err)
	}
	// nothing runs: the command serves the app itself, and what restarts it doesn't run the command again
	out, err := runIn(t, dir, upload...)
	if err != nil || !strings.Contains(out, `"ann@example.com (one command)"`) {
		t.Fatalf("with no server: %v\n%s", err, out)
	}
	if info, err := locallink.Find(app.DataDir()); info != nil || err != nil {
		t.Fatalf("left behind: %+v, %v", info, err)
	}
	wantErr("needs a running app", "logs")

	served := make(chan error, 1)
	app.OnServe().BindFunc(func(e *core.ServeEvent) error { e.InstallerFunc = nil; return e.Next() })
	go func() { served <- apis.Serve(app, apis.ServeConfig{HttpAddr: "127.0.0.1:0"}) }()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if info, _ := locallink.Find(app.DataDir()); info != nil {
			break
		}
		select {
		case err := <-served:
			t.Fatal(err)
		default:
		}
		if time.Now().After(end) {
			t.Fatal("no link")
		}
	}
	if out, err := runIn(t, dir, "example", "manifest"); err != nil || !strings.Contains(out, "pb_hooks/main.pb.js") {
		t.Fatalf("with a server: %v\n%s", err, out)
	}
	if err := app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ClearBootstrap() }); err != nil {
		t.Error(err)
	}
	if err := <-served; err != nil {
		t.Error(err)
	}
}

func TestStrayRemoteName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	p, err := remoteclient.LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	p.Add("prod", "http://127.0.0.1:1")
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := runIn(t, dir, "example", "manifest", "--remote", "prod"); err == nil || err.Error() != "write --remote=prod" {
		t.Fatal(err)
	}
}
