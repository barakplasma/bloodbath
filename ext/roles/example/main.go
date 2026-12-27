// Command example is a PocketBase app with roles: editors may change every post, and everyone else only reads them. Run
// `go run ./example serve`, then give user@example.com the role editor in PocketBase's dashboard (the field roles).
//
// Logins (ext/devusers, local testing only): superuser admin@example.com / password, and user user@example.com /
// password.
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/roles"
	"pocketone.dev/ext/scopes"
)

func main() {
	app := pocketbase.New()
	devusers.Register(app) // local testing: superuser admin@example.com and user user@example.com, password "password"
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New(), roles.New()}, nil, nil); err != nil {
		log.Fatal(err)
	}
	if err := scopesv1.DeclareApp(app, "main", scopesv1.Scope{Name: "posts", Group: "Blog", Label: "Edit posts", Description: "Write, change and delete every post."}); err != nil {
		log.Fatal(err)
	}
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		err := rolesv1.Contract.Must(e.App).Define(e.App, rolesv1.Setup{
			Roles:       []rolesv1.Role{{Name: "editor", Label: "Editor", Scopes: []string{"posts"}}},
			Collections: []string{"users"},
		})
		if err != nil {
			return err
		}
		if _, err := e.App.FindCollectionByNameOrId("posts"); err != nil {
			posts := core.NewBaseCollection("posts")
			posts.Fields.Add(&core.TextField{Name: "title", Required: true})
			editors := types.Pointer(`@request.auth.scopes ?= "posts"`)
			posts.ListRule, posts.ViewRule = types.Pointer(""), types.Pointer("")
			posts.CreateRule, posts.UpdateRule, posts.DeleteRule = editors, editors, editors
			if err := e.App.Save(posts); err != nil {
				return err
			}
		}
		return e.Next()
	})
	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
