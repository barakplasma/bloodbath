// Package files is a PocketOne extension: an app's superusers look at the files in its folder on the server, in both
// dashboards, from the command line and over MCP. It's read-only. Code folders and logs can be opened and downloaded;
// pb_data is names and sizes.
//
// It provides files/v1 (provider.go), which both dashboards' pages call: ui/main.js in PocketBase's and superdash/ in
// Superdash. It runs inside the app, so on a multisite host each app has its own folder and no other.
package files

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name.
const Name = "files"

//go:embed ui
var uiFiles embed.FS

// Extension provides files/v1 and the Files page.
type Extension struct{}

var _ extkit.Extension = (*Extension)(nil)

// New returns the extension.
func New() *Extension { return &Extension{} }

// Name implements extkit.Extension.
func (*Extension) Name() string { return Name }

// Contracts implements extkit.Declarer.
func (*Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("files/v1", "superdash.pages/v1"), Defaults: extkit.IDs("files/v1"), WorksWith: extkit.IDs("instance.fs/v1")}
}

// Register implements extkit.Extension.
func (*Extension) Register(app core.App, _ extkit.Config) error {
	filesv1.Contract.ProvideDefault(app, newProvider(app))
	provideSuperdash(app)
	screen, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return err
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.UIExtensions = append(se.UIExtensions, core.UIExtension{Name: Name, FS: screen})
		// a preview or a virus scanner asks what a link leads to first; that doesn't use it up
		se.Router.BindFunc(func(e *core.RequestEvent) error {
			if e.Request.Method == http.MethodHead && strings.HasPrefix(e.Request.URL.Path, sharePath) {
				e.Response.Header().Set("Allow", http.MethodGet)
				return e.NoContent(http.StatusMethodNotAllowed)
			}
			return e.Next()
		})
		return se.Next()
	})
	return nil
}

// treeOf is the app's folder (the one instance.fs/v1 names, or the one pb_data is in) and its data folder.
func treeOf(app core.App) (tree, error) {
	dir, err := folder(app)
	if err != nil {
		return tree{}, err
	}
	data, err := filepath.Abs(app.DataDir())
	if err != nil {
		return tree{}, err
	}
	return newTree(dir, data)
}

func folder(app core.App) (string, error) {
	if files, ok := fsv1.Contract.Of(app); ok {
		self, err := files.Instance(context.Background(), fsv1.Self)
		if err != nil {
			return "", err
		}
		dir, err := self.Dir(context.Background())
		if err != nil {
			return "", err
		}
		return filepath.Abs(dir)
	}
	return filepath.Abs(filepath.Dir(app.DataDir()))
}
