---
owners: ["@benallfree"]
version: 0.1.0
title: "Scopes"
group: binary
summary: "What an app's accounts may do, by name: extensions and the app's code declare scopes, and API rules, hooks, pages and contracts check them. A superuser chooses who holds which."
---

# Scopes

A scope is one thing an app's code can do for someone, by name: `posts:publish`, `billing:refunds`. Extensions and the app's
code declare scopes and check them. A superuser decides who holds which, in [roles](../roles/README.md) or in this extension's
settings. A token can be limited to some of its owner's scopes.

## Install

Scopes is built into `pocketone` and on by default. In your own Go build:

```go
extkit.Setup(app, []extkit.Extension{kv.New(), scopes.New()}, nil, nil)
```

The module is `pocketone.dev/ext/scopes`. Without it, or with `scopes: {enabled: false}` in `pocketone.yaml`, only superusers hold
anything, `$scopes` is gone, and API rules that check a scope let nobody in.

## Configure

### Who holds what

An account holds the scopes of its [roles](../roles/README.md), and those of every row it matches in the app's policy:

```
_superusers                         => *@all             (fixed)
users                               => billing           (Billing's default: owners manage their own)
*                                   => llm:usage         (LLM's default: every account reads its own usage)
users where role = 'billing_admin'  => billing:refunds, billing:read@all
```

A row names an auth collection, optionally a filter on the account's own record, and what it gives. The rows come from:

1. **Extensions** (`scopesv1.AddDefault`), and `for` in a declaration.
2. **`pocketone.yaml`**, under `scopes: rows:`.
3. **Settings > Extensions > Scopes** in PocketBase's dashboard, and **Settings > Access > Scopes** in [Superdash](../superdash/README.md).

The dashboard lists all of them. The rows from extensions, the app's code and `pocketone.yaml` have a switch that turns them on or off.
**Add grant** makes your own: who gets it (**Who**, and a filter in **Only those that match**), and what. Click one of yours to change or
remove it. **Edit as text** shows yours, one per line.

```yaml
scopes:
  rows:
    - id: refunds
      who: users
      where: "role = 'billing_admin'"
      grant: [billing:refunds, billing:read@all]
      description: Billing admins refund and see every customer's items.
```

| Key | What it does |
|---|---|
| `who` | An auth collection's name, or `*` for every auth collection. Not `_superusers`: they hold everything already. |
| `where` | Optional. A PocketBase filter run against the account's own record, the syntax of API rules: `role = 'admin'`, `roles.name ?= 'billing_admin'`, `verified = true`. Needs one collection, not `*`. |
| `grant` | Scopes. An extension's can end in `@all`. |
| `id` | Optional; names the row so the dashboard can switch it off (default `yaml.<n>`). |
| `description` | Shown in the dashboard. |

- **`@all` is for everyone's data.** A contract operation on someone's data, such as a subscription, checks whose it is: `billing` lets an
  account act on its own, and `billing@all` on anyone's. Your own scopes don't have it.
- **Superusers hold everything.** That row is fixed.
- **A row that's switched off stays off** while its extension is turned off, and when it's back.
- **When two people edit the rows at once**, the second save is refused.
- **A row that can't work is refused** when it's saved: a collection that isn't an auth collection, a filter that doesn't run, a scope
  that isn't one. In `pocketone.yaml` it stops the app at start.
- **Changes count on the next request**, except what a filter reads from another record, such as a role's name. That counts within ten seconds.

## Use

### Declare scopes

```js
// pb_hooks/scopes.pb.js
$scopes.declare({
  'blog:create': 'Write new posts',
  'blog:publish': { label: 'Publish posts', description: 'Their own and everyone else’s.' },
  'blog:comment': { label: 'Comment on posts', for: ['users'] },
}, { group: 'Blog' })
```

- **Call it each time the app starts**, at the top level of a hook file or a module it loads, or in Pages' `+config.ts`. A migration runs
  only once. A Superdash page's `+superdash.ts` can [declare them too](../superdash/README.md).
- **Nobody holds a new scope** until a role or a row in the settings gives it. `for` is a row that comes with the declaration.
- **Declaring a name that's already declared is an error**, which says where both are. In a hook file the app doesn't start.
- **Names** are lowercase words with `_` inside and `:` between them, 64 characters at most. `blog` includes `blog:read`, and nothing else under it.

| Option | What it does |
|---|---|
| `label` | Its name for people. A string instead of the options is the label. |
| `description` | More about it, when the label doesn't say enough. |
| `for` | The auth collections whose accounts all hold it, such as `['users']`, or `['*']` for every one. A superuser can switch it off. |
| `paths`, `methods` | URL prefixes, and HTTP methods, where a [token limited to the scope](../api-tokens/README.md#scopes) works. |
| `collections` | The only auth collections whose accounts can hold it. |
| `values` | Lets a token hold it for [some values only](../api-tokens/README.md#scopes-with-values), and says what a value is. |
| `group` (second argument) | The heading they're listed under. |

An extension written in Go declares its scopes with `scopesv1.Declare` in `Register`, and an app with `scopesv1.DeclareApp`
([scopes/v1](../contracts/scopes/v1/README.md)). Every contract's scopes are there without declaring them.

### Check scopes

In an API rule:

```
@request.auth.scopes ?= "blog:publish"
```

It's true when the account that asks holds the scope, and false for everyone else, guests included. A change to a role or an account counts
from the next request. Superusers skip API rules.

- **Use `?=`.** With `=`, every scope of the account would have to be that one.
- **Join them with `&&` and `||`** as you need: `@request.auth.scopes ?= "blog:create" && @request.auth.scopes ?= "blog:publish"`.
- **An auth collection with a field of its own called `scopes`** has that field in rules instead. Name yours something else.
- **With more than one auth collection**, a rule that compares `@request.auth.id` with a relation should name the collection too:
  `@request.auth.collectionName = "staff" && ...`.

`$scopes` is in `pb_hooks`, `pb_migrations` and page code:

| Call | What it does |
|---|---|
| `$scopes.can(auth, name, value?)` | Whether the account holds the scope. `true` for a superuser, `false` for `null`. With a value, whether it's for that one. |
| `$scopes.values(auth, name)` | `{ all: true }` when it's for every value, or `{ all: false, values: [...] }`. |
| `$scopes.require(name)` | A middleware for a route. It answers `401` when signed out and `403` without the scope. |
| `$scopes.list()` | Every scope: `{ name, label, description, group, extension, for, paths, methods, collections, values, assignable }`. |
| `$scopes.declare(scopes, { group })` | Declares scopes ([above](#declare-scopes)). |

```js
onRecordUpdateRequest((e) => {
  if (e.record.get('published') && !$scopes.can(e.auth, 'blog:publish')) throw new ForbiddenError('You can’t publish.')
  e.next()
}, 'posts')

routerAdd('POST', '/api/blog/import', (e) => { /* ... */ }, $scopes.require('blog:create'))
```

In Go: `scopesv1.Can(app, e.Auth, "blog:publish")`, and `scopes.Require("blog:create")` for a route.

#### Requests made with a token

When a request comes with a [token](../api-tokens/README.md) limited to some scopes, all of these count only the scopes that both the
account and the token have. That includes a superuser's token.

It holds for the record the request comes with (`e.auth`, `ctx.auth`). One your code loads again from the database isn't limited.

### Contract operations

Each operation of a [contract](../contracts/README.md) needs a scope, which `extkit.Run` checks before the operation runs. In Go, ask what an
account holds with:

```go
gs, err := extkit.GrantsOf(ctx, app, auth) // nil for anonymous; "*@all" for superusers
ok, all := gs.Allows("billing:refunds", false)
```

## Integrations

- [Roles](../roles/README.md): names for sets of scopes, which a superuser gives to people. A row's filter can name a role.
- [API tokens](../api-tokens/README.md), [OAuth Server](../oauth-server/README.md), [MCP](../mcp/README.md): a token or a connected app can be limited to some of the scopes its
  account holds, and `tools/list` shows only the tools they allow.
- [Superdash](../superdash/README.md): a folder of pages can be for accounts with a scope.
- [Settings](../settings/README.md): the rows are also a settings/v1 section, so the CLI and agents can change them.
- [KV](../kv/README.md): what the page saves is stored at `_scopes/settings`.

## Example

The example app gives users with `role = 'billing_admin'` refunds, on top of the defaults.

```go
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
```

## License

MIT
