// Command example runs one PocketOne app with the fleet map and a made-up fleet of six edges (fleet.go).
//
//	go run ./example serve
//
// Open http://127.0.0.1:8090/_/#/fleet-map and sign in with admin@example.com / password (ext/devusers, local testing only).
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	fleetmap "pocketone.dev/ext/fleet-map"
)

func main() {
	app := pocketbase.New()
	devusers.Register(app) // local testing: superuser admin@example.com, password "password"
	if _, err := extkit.Setup(app, []extkit.Extension{
		&madeUpFleet{}, fleetmap.New(),
	}, nil, nil); err != nil {
		log.Fatal(err)
	}
	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
