package roles

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
)

//go:embed ui
var uiFiles embed.FS

// provideScreen adds Settings > Extensions > Roles to PocketBase's dashboard. It reads and changes roles as records. The
// list of scopes, which is the code's, and turning roles on for a collection are routes of its own.
func provideScreen(app core.App) error {
	files, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return err
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.UIExtensions = append(se.UIExtensions, core.UIExtension{Name: Name, FS: files})
		routes := extkit.ExtRoutes(se, Name)
		routes.GET("/scopes", func(e *core.RequestEvent) error {
			all := []scopesv1.Scope{}
			for _, s := range scopesv1.List(e.App) {
				if s.Assignable() {
					all = append(all, s)
				}
			}
			return e.JSON(http.StatusOK, all)
		})
		routes.POST("/collections", func(e *core.RequestEvent) error {
			var asked struct {
				Collection string `json:"collection" form:"collection"`
			}
			if err := e.BindBody(&asked); err != nil {
				return e.BadRequestError("", err)
			}
			if e.App.Settings().Meta.HideControls {
				return e.ForbiddenError("Collections can't be changed here now. Settings > Application has the switch for that.", nil)
			}
			if err := e.App.RunInTransaction(func(tx core.App) error { return turnOn(tx, asked.Collection) }); err != nil {
				return e.BadRequestError(fmt.Sprintf("Roles can't be turned on: %v.", err), err)
			}
			return e.NoContent(http.StatusNoContent)
		})
		return se.Next()
	})
	return nil
}
