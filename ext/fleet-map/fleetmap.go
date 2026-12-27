// Package fleetmap is a PocketOne extension: a map of a fleet's edges in Superdash, at /_/fleet-map, with their requests
// drawn over it as they happen. It reads edge.traffic/v1 (the edges, and what they serve), so it works with
// whatever manages the fleet.
//
// The page's script calls the contract from the browser, with a token that token.ts gives a signed-in superuser for a
// minute at a time: Superdash keeps the sign-in in a cookie that scripts can't read and the API ignores.
package fleetmap

import (
	"embed"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name, and the page's address under /_/.
const Name = "fleet-map"

//go:embed all:superdash
var superdashFiles embed.FS

// Extension adds the map to Superdash.
type Extension struct{}

var _ extkit.Extension = (*Extension)(nil)

// New returns the extension.
func New() *Extension { return &Extension{} }

// Name implements [extkit.Extension].
func (*Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (*Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{
		Implements: extkit.IDs("superdash.pages/v1"),
		Requires:   extkit.IDs("edge.traffic/v1"),
	}
}

// Register implements [extkit.Extension].
func (*Extension) Register(app core.App, _ extkit.Config) error {
	superdashv1.Contract.Provide(app, superdashv1.Folder(Name, superdashFiles, "superdash"))
	return nil
}
