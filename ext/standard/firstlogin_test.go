package standard_test

import (
	"path/filepath"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit/locallink"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/oauth-server/oauthservertest"
	"pocketone.dev/ext/remotes"
	"pocketone.dev/ext/standard"
)

// `serve` in a terminal: once the first superuser is made, the browser signs the folder's commands in through the app's
// own OAuth server, and the login is saved for __local__. The second superuser doesn't ask again.
func TestFirstSuperuserSignsInTheFolder(t *testing.T) {
	t.Setenv("P1_CONFIG_DIR", t.TempDir())
	dataDir := filepath.Join(t.TempDir(), "pb_data")
	oldOpen, oldCan, oldTerm := remoteclient.OpenBrowser, remoteclient.CanOpenBrowser, remotes.AtTerminal
	t.Cleanup(func() {
		remoteclient.OpenBrowser, remoteclient.CanOpenBrowser, remotes.AtTerminal = oldOpen, oldCan, oldTerm
	})
	remoteclient.CanOpenBrowser = func() bool { return true }
	remotes.AtTerminal = func() bool { return true }
	browser := make(chan error, 2)
	remoteclient.OpenBrowser = func(u string) error {
		go func() {
			browser <- oauthservertest.ApproveOrFail(u, oauthservertest.Login{Collection: core.CollectionNameSuperusers, Email: "admin@example.com", Password: "password1234"})
		}()
		return nil
	}
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dataDir, HideStartBanner: true})
	if err := standard.New().Register(app, jsvm.Config{HooksDir: filepath.Join(filepath.Dir(dataDir), "pb_hooks")}); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	app.OnServe().BindFunc(func(e *core.ServeEvent) error { e.InstallerFunc = nil; return e.Next() })
	served := make(chan error, 1)
	go func() { served <- apis.Serve(app, apis.ServeConfig{HttpAddr: "127.0.0.1:0"}) }()
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			select {
			case err := <-served:
				t.Fatalf("the server ended: %v", err)
			case err := <-browser:
				if err != nil {
					t.Fatalf("browser: %v", err)
				}
			default:
			}
			if time.Now().After(end) {
				t.Fatal("no " + what)
			}
		}
	}
	wait("link", func() bool { i, _ := locallink.Find(dataDir); return i != nil })
	addSuperuser(t, app, "admin@example.com", "password1234")
	key := remoteclient.LocalRemote(dataDir, "", false).Key()
	wait("login", func() bool {
		creds, err := remoteclient.LoadCredentials()
		return err == nil && creds.ByURL[key] != nil
	})
	creds, _ := remoteclient.LoadCredentials()
	if cr := creds.ByURL[key]; cr.Via != "oauth" || cr.Email != "admin@example.com" || cr.TokenEndpoint == "" || cr.TokenEndpoint[0] != '/' {
		t.Fatalf("saved login: %+v", cr) // the endpoints without the port, which can change
	}
	remoteclient.OpenBrowser = func(string) error { t.Error("asked again"); return nil }
	addSuperuser(t, app, "second@example.com", "password1234")
	time.Sleep(200 * time.Millisecond)
	if err := app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ClearBootstrap() }); err != nil {
		t.Error(err)
	}
	if err := <-served; err != nil {
		t.Error(err)
	}
}
