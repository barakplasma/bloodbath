// Command example is a PocketBase app whose policy gives billing admins refunds. Run it with `go run . serve`.
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"

	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/scopes"
)

func main() {
	app := pocketbase.New()
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New()}, nil, nil); err != nil {
		log.Fatal(err)
	}
	scopesv1.AddDefault(app, "example", scopesv1.Default{
		Name:        "refunds",
		Who:         "users",
		Where:       "role = 'billing_admin'",
		Grant:       []string{"billing:refunds"},
		Description: "Billing admins may refund.",
	})
	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
