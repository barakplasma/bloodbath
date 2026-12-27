---
owners: ["@benallfree"]
version: 0.0.1
title: "Roles"
group: binary
summary: "Names for sets of scopes, such as Editor, which a superuser makes and gives to the app's accounts. On by default."
---

# Roles

> Walkthrough for app owners: [Roles](docs/index.md). This page is the technical reference.

An app's code [declares scopes](../scopes/README.md) (`blog:create`, `blog:publish`) and checks them. A superuser puts scopes
together into roles (Editor, Admin) and gives accounts one or more roles. An account holds the scopes of all its roles.
Changing what a role may do needs no code.

## Install

Roles is built into `pocketone` and on by default. In your own Go build:

```go
extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New(), roles.New()}, nil, nil)
```

The module is `pocketone.dev/ext/roles`. It needs a provider of [scopes/v1](../contracts/scopes/v1/README.md). The screens are in
PocketBase's dashboard, at **Settings > Extensions > Roles**, and in [Superdash](../superdash/README.md), at **Settings > Access > Roles**.

## Configure

There is nothing to configure. `roles: {enabled: false}` in `pocketone.yaml` turns it off: roles give no scopes then, `$roles` is
gone, and the roles and who has them stay in the database.

An auth collection's accounts can have roles once it's chosen in **Settings > Access > People**, or named in `define` below. That adds a hidden field
called `roles` to it. Remove the field to turn roles off for that collection. Superusers can do everything and never have roles.

## Use

### Start an app with roles, in a migration

```js
// pb_migrations/1700000000_roles.js
migrate((app) => {
  $roles.define({
    roles: [
      { name: 'author', label: 'Author', scopes: ['blog:create'] },
      { name: 'editor', label: 'Editor', scopes: ['blog:create', 'blog:edit_any'] },
    ],
    collections: ['staff'],
  })
})
```

- **It adds what's missing and changes nothing that's there**, so it can run again, and a superuser's edits stay. To change a
  role later in code, load and save its record in `_roles_roles`, whose `scopes` is a list of names.
- **A misspelled scope isn't an error**, because a page may still declare it: the role's form shows it as
  **Not in use**. One that ends in `@all` has to be an extension's that is on.
- **A migration that fails takes it all back.** Everything in the call is checked before anything is saved.
- **A collection object loaded before the call is out of date after it.** Load it again before you save it, or the save
  removes the `roles` field.
- **A role's name** is lowercase, with `-` or `_`.

### In code

Check scopes, with [`$scopes.can` and `@request.auth.scopes`](../scopes/README.md#check-scopes), and never a role's name, so a superuser can
change what a role allows. `$roles` is in `pb_hooks`, `pb_migrations` and page code:

| Call | What it does |
|---|---|
| `$roles.define(setup)` | Adds roles, and turns roles on for collections (above). |
| `$roles.assign(account, names)` | Gives the account these roles and no others. A name that isn't a role's is an error. |
| `$roles.names(auth)` | The names of the account's roles, sorted, to show them. |

`define` and `assign` don't check who is asking. A route that calls `assign` has to.

In Go, use [roles/v1](../contracts/roles/v1/README.md).

### Which scopes a role can have

- **The ones [your app declares](../scopes/README.md#declare-scopes)**, in a hook or on a Superdash page, and the ones extensions declare for this, such as
  `billing:refunds`. A superuser can't add one, since a scope does nothing until some code checks it.
- **One that ends in `@all`**, such as `billing@all`, is for everyone's data, and without it for the account's own.
- **One that nothing declares any more** stays in the roles that have it, marked **Not in use**, and API rules that check it still
  let them in. Untick it to take it out.

### Who can see and change roles

- **Only superusers.** The collection `_roles_roles` has no API rules, and there is no other API for
  it. PocketBase's dashboard turns roles on for a collection with an unpublished route of its own, also for superusers only.
- **The `roles` field is hidden.** PocketBase leaves it out of what anyone but a superuser reads, refuses it in their
  filters and sorts, and ignores it in what they send, whatever the collection's rules and manage rule say. Saving the collection with the
  field shown is refused. If that happened while Roles was off, the field is hidden again when the app starts, with a
  warning in the log.
- **Taking a role away sticks.** PocketBase saves every field of a record, also when the record was loaded a while ago. Roles
  leaves an account's roles as they are now in every save that doesn't change them.
- **Your own code can go around that.** A hook that copies a request's body into a record with `record.set` or `record.load`
  sets any field, this one included.
- **API rules can compare a role's name**, as in `@request.auth.roles.name ?= "editor"`. That sees the account's roles, whatever the request's token
  is limited to. `@request.auth.scopes` counts the limit.

### A role in the policy

A row of [Scopes](../scopes/README.md#who-holds-what)' policy can name a role:

```
staff where roles.name ?= 'editor' => billing:read@all
```

Giving or taking a role from an account, deleting a role, and changing a role's scopes count on the next request. Changing what a role is called
counts for such a row within ten seconds.

## Integrations

| Extension | How they fit |
|---|---|
| [Scopes](../scopes/README.md) | Has the scopes that roles give, and checks them. |
| [Superdash](../superdash/README.md) | Has the screens for roles and for giving them to accounts. |
| [API tokens](../api-tokens/README.md), [OAuth Server](../oauth-server/README.md), [MCP](../mcp/README.md) | A token or a connected app can be limited to some of the scopes that the account's roles give. |
| [Billing](../billing/README.md) | Declares `billing@all`, `billing:refunds` and `billing:admin`, for roles. |
| [Pages](../pages/README.md) | Page code gets `$roles`. |

## Example

The example gives users roles: editors may change every post, and everyone else only reads them.

```go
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
```

## License

MIT
