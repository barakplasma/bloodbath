package clicmdv1

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/locallink"
)

const (
	annClient      = "pocketone.client"
	annDestructive = "pocketone.destructive"
	// defaultRemote is --remote's value when it's given without one. No remote can have this name.
	defaultRemote = "the default remote"
)

// Client marks c as a command that works over HTTP: the binary runs it without opening the app in this folder
// ([IsClient]), and [Ctx.Remote] opens it when it's needed.
func Client(c *cobra.Command) *cobra.Command {
	if c.Annotations == nil {
		c.Annotations = map[string]string{}
	}
	c.Annotations[annClient] = "true"
	return c
}

// IsClient reports whether c is marked with [Client].
func IsClient(c *cobra.Command) bool { return c.Annotations[annClient] != "" }

// Destructive marks c as a command that deletes data or does something that can't be taken back, and gives it the --yes
// flag: [Ctx.Remote] asks before it runs on a linked app.
func Destructive(c *cobra.Command) *cobra.Command {
	if c.Annotations == nil {
		c.Annotations = map[string]string{}
	}
	c.Annotations[annDestructive] = "true"
	yesFlag(c)
	return c
}

func yesFlag(c *cobra.Command) {
	if c.Flags().Lookup("yes") == nil {
		c.Flags().Bool("yes", false, "with --remote: run it without asking first")
	}
}

// RemoteFlag gives c the --remote flag.
func RemoteFlag(c *cobra.Command) {
	if c.Flags().Lookup("remote") != nil {
		return
	}
	c.Flags().StringP("remote", "r", "", "run on another app: a linked remote's `name` (--remote=prod), a URL, or the default remote when no name is given")
	c.Flags().Lookup("remote").NoOptDefVal = defaultRemote
}

// RemoteName is the remote --remote names, "" for the project's default one. given is false for the app in this folder.
func RemoteName(fs *pflag.FlagSet) (name string, given bool) {
	f := fs.Lookup("remote")
	if f == nil || !f.Changed || f.Value.String() == remoteclient.LocalName {
		return "", false
	}
	if v := f.Value.String(); v != defaultRemote {
		name = v
	}
	return name, true
}

// strayRemote catches `--remote prod`, which reads as --remote and an argument.
func strayRemote(c *cobra.Command, args []string) error {
	name, given := RemoteName(c.Flags())
	if !given || name != "" || len(args) == 0 {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	p, err := remoteclient.LoadProject(dir)
	if err == nil && p.Get(args[0]) != nil {
		return fmt.Errorf("write --remote=%s", args[0])
	}
	return nil
}

type ctxKey struct{}

// From is the running command's Ctx, for a cobra command given to [Provide].
func From(c *cobra.Command) *Ctx {
	x, _ := c.Context().Value(ctxKey{}).(*Ctx)
	if x == nil {
		panic("clicmdv1.From: " + c.CommandPath() + " wasn't mounted, or isn't marked with Client")
	}
	return x
}

// run runs a [Client] command and stops the server it started, also when it's interrupted.
func (c *Ctx) run(run func(*Ctx, []string) error, args []string) error {
	ctx, cancel := signal.NotifyContext(c.Context, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	c.Context = context.WithValue(ctx, ctxKey{}, c)
	before := c.Cmd.Context()
	c.Cmd.SetContext(c.Context)
	defer c.Cmd.SetContext(before)
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("%s: %v", c.Cmd.CommandPath(), r)
			}
		}()
		err := run(c, args)
		if c.stop != nil {
			c.stop()
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	// it's told to stop; one that waits for an answer at the terminal never hears it
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("interrupted")
	}
}

// Remote is the app the command talks to: the one --remote names, else the app in this folder ([remoteclient.LocalName]).
// It prints which app that is on stderr ([remoteclient.Client.PrintTarget]), so call it once.
//
// With --remote and no login it still returns the client, unauthenticated, so public operations work and the rest fail
// with the remote's own "sign in first". The app in this folder is the one `serve` runs; when none runs, it's started
// for this command and stopped after it. It asks for a sign-in when there's none and someone is there to answer.
//
// A [Destructive] command with --remote asks here whether to go on, so check its arguments first.
func (c *Ctx) Remote() (*remoteclient.Client, error) {
	name, given := RemoteName(c.Cmd.Flags())
	if !given {
		rc, err := c.Local()
		if err != nil {
			return nil, err
		}
		if err := c.signIn(rc); err != nil {
			return nil, err
		}
		rc.PrintTarget()
		return rc, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	rc, err := remoteclient.Open(dir, name)
	if err != nil && (rc == nil || !errors.Is(err, remoteclient.ErrNotLoggedIn)) {
		return nil, err
	}
	rc.PrintTarget()
	if err := c.confirm(rc); err != nil {
		return nil, err
	}
	return rc, nil
}

// confirm asks before a [Destructive] command runs on rc, a linked app. With no terminal to ask in, it's an error.
func (c *Ctx) confirm(rc *remoteclient.Client) error {
	if !c.destructive || rc.Token == "" { // with no login, the app refuses the call
		return nil
	}
	if yes, err := c.Flags().GetBool("yes"); err != nil || yes {
		return err
	}
	what := c.Cmd.CommandPath() + " on " + rc.Remote.Name
	if rc.Remote.Name != rc.Remote.URL {
		what += " (" + rc.Remote.URL + ")"
	}
	in := c.Cmd.InOrStdin()
	if !remoteclient.IsTerminal(in) {
		return fmt.Errorf("pass --yes to run %s", what)
	}
	fmt.Fprintf(remoteclient.TargetOut, "Run %s? (y/N) ", what)
	answer := make(chan bool, 1)
	go func() {
		defer extkit.Recover(nil, "clicmdv1: confirm")
		answer <- remoteclient.ReadYes(in)
	}()
	select {
	case yes := <-answer:
		if !yes {
			return errors.New("nothing was run")
		}
		return nil
	case <-c.Done(): // Ctrl-C
		fmt.Fprintln(remoteclient.TargetOut)
		return errors.New("interrupted; nothing was run")
	}
}

// signIn makes sure rc, the app in this folder, has a login that works.
func (c *Ctx) signIn(rc *remoteclient.Client) error {
	if rc.Token != "" {
		ctx, cancel := context.WithTimeout(c, 20*time.Second)
		defer cancel()
		w, err := rc.Whoami(ctx)
		if err == nil && w.Auth != nil || errors.Is(err, remoteclient.ErrNoWhoami) {
			return nil
		}
		if err != nil && !remoteclient.IsStatus(err, http.StatusUnauthorized) && !remoteclient.IsStatus(err, http.StatusForbidden) {
			return err
		}
	}
	in := c.Cmd.InOrStdin()
	if !remoteclient.IsTerminal(in) {
		return fmt.Errorf("sign in to the app in this folder first: run '%s login': %w", extkit.Command, remoteclient.ErrNotLoggedIn)
	}
	ctx, cancel := context.WithTimeout(c, 10*time.Minute)
	defer cancel()
	// on stderr: stdout is the command's own output
	res, err := remoteclient.Login(ctx, rc, remoteclient.LoginOptions{Browser: remoteclient.OAuthLogin}.AskIn(in, remoteclient.TargetOut))
	if err != nil {
		return err
	}
	rc.Token, rc.TokenSource, rc.Email = res.Credential.Token, "saved login ("+res.Credential.Via+")", res.Credential.Email
	return nil
}

// Serving says the command needs an app that keeps running, so [Ctx.Remote] doesn't start one for it.
func (c *Ctx) Serving() { c.serving = true }

// How long a command waits for a server that is starting or stopping, or for another command's.
const waitForServer = 15 * time.Second

// Local connects to the app in this folder with its saved login, if there is one: the app `serve` runs, else one started
// for this command.
func (c *Ctx) Local() (*remoteclient.Client, error) {
	dataDir := c.app.DataDir()
	if _, err := os.Stat(filepath.Join(dataDir, "data.db")); err != nil {
		return nil, fmt.Errorf("there's no app in this folder (no %s): run '%s serve' to make one, or name a linked app with --remote", dataDir, extkit.Command)
	}
	for end := time.Now().Add(waitForServer); ; {
		info, err := locallink.Find(dataDir)
		if info != nil {
			return openLocal(dataDir, info.URL, false)
		}
		if err == nil {
			if c.serving {
				return nil, fmt.Errorf("'%s' needs a running app, and none runs in this folder: start it with '%s serve', or name a linked app with --remote", c.Cmd.CommandPath(), extkit.Command)
			}
			release, ok, herr := locallink.Hold(c.app, dataDir)
			if herr != nil {
				return nil, herr
			}
			if ok {
				url, stop, err := serveFor(c.app)
				if err != nil {
					release()
					return nil, err
				}
				c.stop = func() { stop(); release() }
				return openLocal(dataDir, url, true)
			}
		} else if !errors.Is(err, locallink.ErrNoAddress) || time.Now().After(end) {
			return nil, err
		}
		select {
		case <-c.Done():
			return nil, c.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func openLocal(dataDir, url string, started bool) (*remoteclient.Client, error) {
	rc, err := remoteclient.OpenRemote(remoteclient.LocalRemote(dataDir, url, started))
	if err != nil && !errors.Is(err, remoteclient.ErrNotLoggedIn) {
		return nil, err
	}
	if err != nil {
		rc.Token = "" // an expired one
	}
	return rc, nil
}

// OpenApp opens the app in this folder without serving it, for a [Client] command that works on its files. It's closed
// when the command ends.
func (c *Ctx) OpenApp() (core.App, error) {
	if !c.app.IsBootstrapped() {
		if err := c.app.Bootstrap(); err != nil {
			return nil, err
		}
		c.stop = func() { closeApp(c.app) }
	}
	return c.app, nil
}

func closeApp(app core.App) {
	_ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ClearBootstrap() })
}

// serveFor serves app on a free port of this machine, for one command.
func serveFor(app core.App) (url string, stop func(), err error) {
	if !app.IsBootstrapped() {
		if err := app.Bootstrap(); err != nil {
			return "", nil, err
		}
	}
	n, err := app.CountRecords(core.CollectionNameSuperusers, dbx.Not(dbx.HashExp{"email": core.DefaultInstallerEmail}))
	if err == nil && n == 0 {
		err = fmt.Errorf("this app has no superuser yet: run '%[1]s serve' to make one in the browser, or '%[1]s superuser upsert EMAIL PASS'", extkit.Command)
	}
	if err != nil {
		closeApp(app)
		return "", nil, err
	}
	listening := make(chan string, 1)
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Priority: 9999, // after the app's own handlers, whatever address they set
		Func: func(e *core.ServeEvent) error {
			e.InstallerFunc, e.StartBannerFunc = nil, nil
			app.Cron().Stop() // PocketBase started it just before (priority 999)
			e.Server.Addr = "127.0.0.1:0"
			base := e.Server.BaseContext
			e.Server.BaseContext = func(l net.Listener) context.Context {
				listening <- "http://" + l.Addr().String()
				return base(l)
			}
			return e.Next()
		},
	})
	// a restart would run this command again. What it was for (a staged restore, new migrations) happens at the next start
	app.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		Priority: -10000,
		Func: func(e *core.TerminateEvent) error {
			if e.IsRestart {
				return nil
			}
			return e.Next()
		},
	})
	served := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				served <- fmt.Errorf("the app failed to start: %v", r)
			}
		}()
		served <- apis.Serve(app, apis.ServeConfig{HttpAddr: "127.0.0.1:0"})
	}()
	select {
	case url = <-listening:
		return url, func() { closeApp(app); <-served }, nil
	case err = <-served:
		closeApp(app)
		if err == nil {
			err = errors.New("the app stopped as it started")
		}
		return "", nil, err
	}
}
