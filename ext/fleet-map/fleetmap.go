// Package fleetmap is a PocketOne extension: a map of a fleet's edges in PocketBase's dashboard, at #/fleet-map, with
// their requests drawn over it as they happen. It reads edge.traffic/v1 (the edges, and what they serve), so it works with
// whatever manages the fleet. The screen is ui/main.js, and Superdash's is superdash/.
package fleetmap

import (
	"embed"
	"io/fs"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name.
const Name = "fleet-map"

//go:embed ui
var uiFiles embed.FS // PocketBase's dashboard

//go:embed all:superdash
var superdashFiles embed.FS

// Extension adds the map to the dashboard.
type Extension struct{}

var _ extkit.Extension = (*Extension)(nil)

// New returns the extension.
func New() *Extension { return &Extension{} }

// Name implements [extkit.Extension].
func (*Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (*Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("superdash.pages/v1"), Requires: extkit.IDs("edge.traffic/v1")}
}

// Register implements [extkit.Extension].
func (*Extension) Register(app core.App, _ extkit.Config) error {
	files, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return err
	}
	superdashv1.Contract.Provide(app, superdashv1.Folder(Name, superdashFiles, "superdash"))
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.UIExtensions = append(se.UIExtensions, core.UIExtension{Name: Name, FS: files})
		return se.Next()
	})
	return nil
}
