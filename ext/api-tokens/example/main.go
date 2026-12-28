// Command example runs one PocketOne app with API tokens: Settings → Extensions → API tokens in the dashboard, the token API (/api/_c/api-tokens/v1)
// and the `token` command.
//
//	go run ./example serve
//	go run ./example token create --superuser admin@example.com --name ci
//	curl -H "Authorization: Bearer pbt_..." http://127.0.0.1:8090/api/collections
//
// Logins (ext/devusers, local testing only): dashboard admin@example.com / password, app user user@example.com / password.
package main

import (
	"log"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/api-tokens"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/scopes"
	"pocketone.dev/ext/settings"
)

func main() {
	app := pocketbase.New()
	devusers.Register(app) // local testing: superuser admin@example.com and user user@example.com, password "password"

	apitokens.MustRegister(app, apitokens.Config{
		Collections: []string{"_superusers", "users"}, // who may own tokens
	})
	// a scope of the app's own, which every account in users holds: a token limited to it only works under /api/hello
	err := scopesv1.DeclareApp(app, "main", scopesv1.Scope{Name: "hello", Label: "Say hello", For: []string{"users"}, Paths: []string{"/api/hello"}, Methods: []string{"GET"}})
	if err != nil {
		log.Fatal(err)
	}
	// Setup closes registration, so it comes last.
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), settings.New(), scopes.New()}, nil, nil); err != nil {
		log.Fatal(err)
	}
	clicmdv1.Mount(app, app.RootCmd) // the token command; the standard set does this for pocketone

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/hello", func(e *core.RequestEvent) error {
			return e.JSON(http.StatusOK, map[string]any{"hello": e.Auth.Email()})
		}).Bind(apis.RequireAuth(), scopes.Require("hello"))
		return se.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
