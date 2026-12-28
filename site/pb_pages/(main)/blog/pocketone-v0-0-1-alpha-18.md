---
title: "PocketOne alpha.18: roles, a blog starter kit, and npm packages in hooks"
description: PocketOne v0.0.1-alpha.18 adds Node and web APIs to hooks, a Files page, a second dashboard called Superdash, roles for your users, and a blog starter kit called PocketPress.
date: 2026-12-27T19:32:33-08:00
author: Ben Allfree
tags: release
image: /blog/img/pocketone-v0-0-1-alpha-18-social.png
---

This is a big release, and several things were renamed or moved, so read the upgrade steps before you update.

## Node and web APIs in hooks

Hooks and page code now have `fetch`, streams, `crypto.subtle` and many of Node's built-in modules. That means npm packages like `pdfkit`, `axios` and `jsonwebtoken` run in your app without a build step. You can also move slow work to a `Worker`, which has its own thread, and import a `.wasm` file to run code written in Rust, Go, C or Zig.

There are examples of each in [Web and Node APIs in your hooks](/blog/web-and-node-apis-in-your-hooks), along with a list of what doesn't run.

## Files page

Superusers can now read an app's code and logs on the server from a browser, and download them. The page is in both dashboards, and it can't change anything. [@boustanihani](https://github.com/boustanihani) asked for it on GitHub. [The post about it](/blog/files-page) has pictures.

## Commands and `--remote`

A command now runs on the app in your folder. If you add `--remote`, it runs on an app you linked:

```bash
pocketone files list            # the app in this folder
pocketone files list --remote   # the app you linked
```

Each command prints which app it's using, and one that deletes data on a linked app asks first. `pocketone remote` is gone. [Remote commands](/blog/remote-commands) explains the rest.

## Superdash

Every app has a second dashboard now, called [Superdash](/docs/superdash). PocketBase's dashboard is still the one that opens, and a link at the top of it switches you over. You can let your app's own users sign in to both of them, and they only see what you've opened to them.

The settings pages for extensions are in both dashboards, and so are Mail and Billing.

## Roles

You can now give people roles, such as Editor or Author. In a hooks file, you list the things people can do in your app:

```js
$scopes.declare({
  'posts:write': 'Write posts',
  'posts:publish': 'Publish posts',
})
```

Then you make the roles in the dashboard, tick what each one can do, and give them to people. A hook checks with `$scopes.can(e.auth, 'posts:publish')`, and an API rule with `@request.auth.scopes ?= "posts:publish"`. [Roles](/docs/superdash/roles) has the rest.

## PocketPress

PocketPress is a new starter kit for a blog and CMS. Authors write posts and send them for review, editors publish them, and admins look after the pages and the menu too. Readers can make an account and comment, and an agent can write and publish over MCP.

```bash
pocketone pages create myblog --starter pocketpress
```

The screens for writing are in both dashboards. They're ordinary files in your app, so you can also use them as an example for your own. [PocketPress](/docs/starters/pocketpress) shows how to set it up.

## Skills over MCP

Your app can hand a skill to every agent that connects over MCP, with one line in a hooks file. [This post](/blog/your-app-can-teach-agents-how-to-use-it) shows how.

## Limits and fixes

- Hooks have no memory or time limits when you run your own app with the `pocketone` binary. You can set limits in `pocketone.yaml`. Apps on a shared host keep theirs.
- When two saves replaced the same record's file at the same time, the old files could stay in storage. Anyone allowed to update a file field could fill the disk that way. New saves clean up after themselves, but files that were already left behind stay there.
- A deploy that would nearly fill the server's disk is refused before it stores anything.
- `===`, `includes` and `Set` work on records in hooks. `list[0] === list[0]` used to be `false`.
- Requests are faster, because `robots.txt` settings are no longer read from the database twice for each one.

## Install

```bash
brew install pocketonehq/tap/pocketone
```

You can also run `curl -fsSL https://pocketone.dev/install.sh | sh` on macOS and Linux, or use Scoop on Windows ([Installation](/docs/installation)).

## Upgrade

1. Stop `pocketone dev` if it's running.
2. If your hooks use `$wasm`, change them to load the `.pb.wasm` file with `require()` and call its `run()` or `runJSON()`, because `$wasm` is gone. Remove the `wasm` section from `pocketone.yaml` if you have one. The app won't start with it.
3. If `pocketone.yaml` has an `access` section, rename it to `scopes`. The app won't start until you do.
4. Run `pocketone upgrade` on your computer, and then on the server.

These also changed:

- **Hook files run in strict mode.** If one fails with `ReferenceError: 'name' is not defined`, declare that variable with `let` or `const`.
- **Scripts that use the CLI** need `--remote` in place of the word `remote`. `logs` and `restart` need it too. Commands that delete data on a linked app need `--yes`, and `pull` needs `--force` to overwrite files you edited.
- **The key-value store** only answers code in your app. Its HTTP API, CLI commands and MCP tools are gone, so add a route in `pb_hooks` if you used them.
- **`$apiTokens`** is now `$scopes`. API rules that read an `x_token_scope_` header let nobody in, so change those to `@request.auth.scopes`. The [steps](https://github.com/pocketonehq/pocketone/blob/main/ext/api-tokens/CHANGELOG.md) are in the API tokens changelog.
- **`$bulkmail.send`** is part of the transaction you call it in. Remove the `app` option from your calls.
- **`$mcp.addEndpoint`** throws if `roles` is empty. Remove `roles` from a tool that everyone should see.

The [release notes](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.18) have every step, including the ones for Go builds.
