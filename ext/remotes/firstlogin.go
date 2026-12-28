package remotes

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/locallink"
)

// AtTerminal reports whether someone sits at the server's terminal (tests replace it).
var AtTerminal = func() bool { return remoteclient.IsTerminal(os.Stdin) && remoteclient.IsTerminal(os.Stdout) }

// loginAfterFirstSuperuser signs the commands of this folder in once its first superuser is made while `serve` runs in a
// terminal: the sign-in page opens in the browser, and the login is saved for __local__. Without a terminal, or when it
// isn't finished, the first command that needs a login asks for it.
func loginAfterFirstSuperuser(app core.App) {
	var serving, asked atomic.Bool
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		serving.Store(e.Server != nil && !extkit.OneCommand(e.App) && AtTerminal())
		return e.Next()
	})
	app.OnRecordAfterCreateSuccess(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordEvent) error {
		if serving.Load() && e.Record.Email() != core.DefaultInstallerEmail && !asked.Load() {
			n, err := e.App.CountRecords(core.CollectionNameSuperusers, dbx.Not(dbx.HashExp{"email": core.DefaultInstallerEmail}))
			if err == nil && n == 1 && asked.CompareAndSwap(false, true) {
				extkit.Go(app, "first login", func(ctx context.Context) { firstLogin(ctx, app.DataDir()) })
			}
		}
		return e.Next()
	})
}

func firstLogin(ctx context.Context, dataDir string) {
	info, err := locallink.Find(dataDir)
	if err != nil || info == nil {
		return // another server's folder, or no link: a command says what is wrong
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cl := &remoteclient.Client{Remote: remoteclient.LocalRemote(dataDir, info.URL, false), HTTP: remoteclient.NewHTTPClient()}
	fmt.Fprintf(os.Stdout, "\nSign in once more so %s commands in this folder can use the app.\n", extkit.Command)
	if _, err := remoteclient.Login(ctx, cl, remoteclient.LoginOptions{Browser: BrowserLogin, Out: os.Stdout}); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stdout, "Not signed in (%v). Run '%s login' when you need it.\n", err, extkit.Command)
	}
}
