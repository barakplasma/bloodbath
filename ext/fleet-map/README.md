---
owners: ["@benallfree"]
version: 0.0.1
title: "Fleet Map"
group: many
summary: "A live map in the dashboard of a fleet's edges and the requests they serve."
---

# Fleet Map

A page in the dashboard, **Fleet**, with a fleet's edges on a map and their requests drawn
over it as they happen. It works with whatever manages the fleet, such as a [mothership](../mothership/README.md).

## Install

Add it to the app that manages the fleet:

```go
set.Add(fleetmap.New())
```

It needs [edge.traffic/v1](../contracts/edge/traffic/v1/README.md), and an app without it doesn't start with the map. The module is `pocketone.dev/ext/fleet-map`.

## Configure

There are no settings. An edge is on the map when its `region` is a code the map knows, such as `lax`, `fra` or `sgp`
(the list is in [main.js](ui/main.js)). The page names the edges it has no place for.

## Use

In the dashboard (`/_/`), open **Fleet** in the header. Only superusers can.

- **Dots** are edges: green is online, orange is draining or 30 seconds without a heartbeat, and red is offline
  or 60 seconds without one.
- **Moving points** are requests that another edge served: blue on the way there, and on the way back green, orange (4xx)
  or red (5xx). **Rings** are requests that the edge served itself. The page draws a sample of up to 40 requests
  per edge each second, and says how many there were.
- **Click an edge** for its last report: requests, errors, where its visitors are, and its busiest hosts and IP addresses.

Edges send samples only while someone has the page in front. The map's pictures come from OpenStreetMap, which sees the
browser's IP address and the dashboard's address.

## Integrations

| Extension | How they fit |
|---|---|
| [Superdash](../superdash/README.md) | The same map is at Fleet > Map there. |
| [Mothership](../mothership/README.md) | Provides the contract for its edges. |

## Example

```go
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
```

## License

MIT
