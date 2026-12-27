package litestream

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	litestreamv1 "pocketone.dev/ext/contracts/litestream/v1"
	"pocketone.dev/ext/extkit"
)

// MustRegister adds point-in-time restore to a single PocketBase app (call before app.Start) and the `litestream`
// command (cli.commands/v1). It panics on error, like PocketBase's own extensions.
func MustRegister(app *pocketbase.PocketBase, cfg Config) *Extension {
	p, err := Register(app, cfg)
	if err != nil {
		panic(err)
	}
	return p
}

// Register is [MustRegister] returning the error.
func Register(app *pocketbase.PocketBase, cfg Config) (*Extension, error) {
	p := New(cfg)
	if err := p.SetupApp(app, AppConfig{}); err != nil {
		return nil, err
	}
	// close the stores after the app's own terminate (and litestream's detach) has run
	app.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		Priority: -1000,
		Func: func(e *core.TerminateEvent) error {
			err := e.Next()
			if !e.IsRestart {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = p.Close(ctx)
			}
			return err
		},
	})
	return p, nil
}

// Command returns the `litestream` command: status and restore, on the app in this folder or a linked one, and restore
// into a file.
func (p *Extension) Command(app core.App) *cobra.Command {
	cmd := &cobra.Command{Use: Name, Short: "Point-in-time restore of the database"}
	status := &cobra.Command{
		Use: "status", Short: "Show the restorable window and history size", Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(c *cobra.Command, _ []string) error {
			x := clicmdv1.From(c)
			caller, err := x.Caller(litestreamv1.Contract.ID())
			if err != nil {
				return err
			}
			var st litestreamv1.Status
			if err := caller.Call(x, http.MethodGet, "", nil, &st); err != nil {
				return err
			}
			if st.Window == nil {
				fmt.Fprintln(x.Out, "No history yet.")
			} else {
				fmt.Fprintf(x.Out, "Restorable: %s – %s\n", st.Window.Earliest.Local().Format(time.RFC3339), st.Window.Latest.Local().Format(time.RFC3339))
			}
			fmt.Fprintf(x.Out, "Destination: %s %s\nHistory size: %d KiB\nRetention: %s\n", st.Destination, st.Label, st.Size/1024, st.Retention)
			if l := st.Last; l != nil {
				fmt.Fprintf(x.Out, "Last restore: to %s at %s %s\n", l.At.Local().Format(time.RFC3339), l.Done.Local().Format(time.RFC3339), l.Error)
			}
			return nil
		},
	}
	var at, to string
	restore := &cobra.Command{
		Use:   "restore",
		Short: "Restore the database as it was at --at, in place or into a file (--to)",
		Long: "Puts the database back as it was at --at. A running app restarts to apply it; with none running, it's applied at " +
			"the next start. With --to, writes the database as it was then into that file instead, for the app in this folder only " +
			"(any time, also on a fresh machine with the same bucket config).",
		Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(c *cobra.Command, _ []string) error {
			x := clicmdv1.From(c)
			t, err := clicmdv1.ParseTime(at)
			if err != nil {
				return fmt.Errorf("--at: %w", err)
			}
			if to != "" {
				if _, other := clicmdv1.RemoteName(c.Flags()); other {
					return errors.New("--to works on the app in this folder, not with --remote")
				}
				if _, err := x.OpenApp(); err != nil {
					return err
				}
				_, retention := p.resolve(AppConfig{})
				return restoreTo(x, &appHistory{p: p, app: app, retention: retention}, t, to)
			}
			rc, err := x.Remote()
			if err != nil {
				return err
			}
			var res litestreamv1.RestoreResult
			caller := extkit.NewCaller(litestreamv1.Contract.ID(), rc.Remote.URL, rc.Token, rc.HTTP)
			if err := caller.Call(x, http.MethodPost, "restore", litestreamv1.RestoreInput{At: t}, &res); err != nil {
				return err
			}
			if rc.Remote.Started() {
				res.Message = "Staged. The database is swapped in at the next start (the current one is kept in pb_data/litestream/before-restore.db)."
			}
			fmt.Fprintln(x.Out, res.Message)
			return nil
		},
	}
	restore.Flags().StringVar(&at, "at", "", "time to restore to: 2026-11-10T15:00:00Z, 2026-11-10 15:00 (local time) or -2h")
	restore.Flags().StringVar(&to, "to", "", "write into this file instead of restoring in place")
	_ = restore.MarkFlagRequired("at")
	clicmdv1.Destructive(restore)
	for _, c := range []*cobra.Command{status, restore} {
		clicmdv1.RemoteFlag(c)
		cmd.AddCommand(clicmdv1.Client(c))
	}
	return cmd
}
