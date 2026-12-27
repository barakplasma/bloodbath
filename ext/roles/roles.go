// Package roles is a PocketOne extension: roles for the accounts of an app. It provides roles/v1 and gives page code,
// pb_hooks and pb_migrations $roles. A superuser makes roles out of scopes and gives them to accounts, which then hold those
// scopes (scopes/v1). The app's code and API rules check scopes.
package roles

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/js"
)

// Name is the extension's name.
const Name = "roles"

// Extension provides roles/v1 and $roles.
type Extension struct{}

var (
	_ extkit.Extension = (*Extension)(nil)
	_ extkit.JSBinder  = (*Extension)(nil)
	_ extkit.Migrator  = (*Extension)(nil)
	_ js.Typer         = (*Extension)(nil)
)

// New returns the extension.
func New() *Extension { return &Extension{} }

// Name implements [extkit.Extension].
func (*Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (*Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("roles/v1", "superdash.pages/v1"), Defaults: extkit.IDs("roles/v1"),
		WorksWith: extkit.IDs("scopes/v1")} // without it a role is only a name
}

// Register implements [extkit.Extension].
func (x *Extension) Register(app core.App, _ extkit.Config) error {
	rolesv1.Contract.ProvideDefault(app, store{})
	provideSuperdash(app)
	if err := provideScreen(app); err != nil {
		return err
	}
	guardField(app)
	guardRequests(app)
	guardRules(app)
	checkScopes(app)
	scopesv1.AddSource(app, scopesOf)
	keepCurrent(app)

	// the app's own migrations may use $roles, so its table is there first: as soon as the database is open
	setUp := func(app core.App) error {
		_, err := extkit.MigrateUp(app, Name, x.Migrations())
		return err
	}
	if app.IsBootstrapped() {
		return setUp(app)
	}
	app.OnBootstrap().Bind(&hook.Handler[*core.BootstrapEvent]{
		Id: "__rolesSetUp__", Priority: 1000, // innermost: its part after Next runs before other extensions'
		Func: func(e *core.BootstrapEvent) error {
			if err := e.Next(); err != nil {
				return err
			}
			return setUp(e.App)
		},
	})
	return nil
}
