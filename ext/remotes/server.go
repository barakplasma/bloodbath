package remotes

import (
	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	remotev1 "pocketone.dev/ext/contracts/remote/v1"
)

// WhoamiPath is the discovery route: remote/v1's root.
const WhoamiPath = remoteclient.WhoamiPath

// Config for the server half.
type Config struct {
	// Restart restarts the app for remote/v1's restart (default app.Restart(); for an isolate, as under Pocker,
	// that restarts only this app). Tests replace it.
	Restart func(app core.App) error
}

// MustRegister is [Register] that panics on error.
func MustRegister(app core.App, cfg Config) {
	if err := Register(app, cfg); err != nil {
		panic(err)
	}
}

// Register provides remote/v1 on app (whoami at /api/_c/remote/v1, status, restart, logs) and the
// link, unlink, login, logout and whoami commands (cli.commands/v1).
func Register(app core.App, cfg Config) error {
	// remote/v1 (whoami at /api/_c/remote/v1, status, restart, logs); the contracts' seal mounts its routes
	remotev1.Contract.ProvideDefault(app, &remote{app: app, restart: cfg.Restart})
	clicmdv1.Provide(app, Commands()...)
	loginAfterFirstSuperuser(app)
	return nil
}
