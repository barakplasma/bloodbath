// Command example runs one PocketOne app with API tokens and the OAuth server: its sign-in and consent pages, its
// metadata at /.well-known/oauth-authorization-server, and the `oauth clients` command. Sign in to it from another
// terminal with `pocketone login http://127.0.0.1:8090`.
//
//	go run ./example serve
//	go run ./example oauth clients add --name "My app" --redirect http://127.0.0.1:3000/callback
//
// Logins (ext/devusers, local testing only): dashboard admin@example.com / password, app user user@example.com / password.
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"pocketone.dev/ext/api-tokens"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/oauth-server"
)

func main() {
	app := pocketbase.New()
	devusers.Register(app) // local testing: superuser admin@example.com and user user@example.com, password "password"

	// the access tokens the server issues are API tokens, and its key is in the Key-Value Store
	exts := []extkit.Extension{kv.New(), apitokens.New(apitokens.Config{}), oauthserver.New(oauthserver.Config{
		Branding: oauthserver.Branding{Accent: "#4f46e5", Footer: "Example OAuth server"},
	})}
	if _, err := extkit.Setup(app, exts, nil, nil); err != nil {
		log.Fatal(err)
	}
	clicmdv1.Mount(app, app.RootCmd) // the oauth and token commands; the standard set does this for pocketone

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
