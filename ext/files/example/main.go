// Command example is a PocketBase app with the Files page. Run `go run . superuser upsert you@example.com <password>`,
// then `go run . serve`, and open Files in the dashboard at http://127.0.0.1:8090/_/.
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"

	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/files"
)

func main() {
	app := pocketbase.New()
	if _, err := extkit.Setup(app, []extkit.Extension{files.New()}, nil, nil); err != nil {
		log.Fatal(err)
	}
	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
