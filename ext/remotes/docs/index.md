---
title: Remote CLI
description: Run commands on the app in your folder, or on any app you've linked, from your terminal, a script or an agent.
path: /docs/remote
section: Deploy and run
---

# Remote CLI

Everything an extension lets you do to an app, you can do three ways:

- the `pocketone` command, on the app in your folder or on one you've linked;
- the REST API, from a script or another service;
- MCP, from an AI agent.

Nobody writes these by hand. Each extension API is a [contract](/docs/contracts): a Go interface with one method per
operation. PocketOne generates the command, the endpoint and the tool from that interface. Install an extension, or
use a host that provides a contract, and its commands show up in the `pocketone` you already have. There's no other
tool to install.

## From your terminal

A command runs on the app in the current folder:

```bash
pocketone litestream status
pocketone settings list
```

If `pocketone serve` is running there, the command uses that server. If not, it starts the app, runs, and stops it again.
`restart`, `logs` and `bulkmail start` need a server that is already running.

Commands also work in a folder inside the app, such as `pb_hooks`. They use the nearest folder above that has
`pocketone.yaml`, `pb_data`, `pb_hooks`, `pb_migrations`, `pb_pages` or `pb_public`, and print which one. The search stops at
the top of the git repository. To make a new app in a folder inside another one, run `pocketone serve --dir=pb_data` there
the first time.

To run commands on another app, link it once and add `--remote`:

```bash
pocketone link https://myapp.example.com --name prod   # signs in too
pocketone litestream status --remote=prod
pocketone litestream restore --at -2h --remote=prod
pocketone whoami --remote=prod   # who you are there, your token's scopes, and the contracts the app offers
```

`--remote` without a name is the project's default app, the first one you linked. `pocketone link` lists them, and
`pocketone link --default prod` changes the default. `deploy`, `dev` and `pull` always use a linked app.

A command that deletes data or can't be taken back, such as `litestream restore` or `bulkmail start`, asks before it runs
on a linked app:

```text
Run pocketone litestream restore on prod (https://myapp.example.com)? (y/N)
```

In a script or CI, add `--yes`. Without it the command stops there.

The app in your folder needs a sign-in too, so its hooks see which superuser made a change. When you create your first
superuser while `pocketone serve` runs in a terminal, your browser opens once more to sign the commands in. For an app you
already have, the first command asks.

Sign in as one of the app's superusers: deploys, logs and restarts need one. `login` opens your browser if the app has
PocketOne's [OAuth server](/docs/extensions/oauth-server), which is on by default. Otherwise, as with stock PocketBase,
it asks in the terminal for the superuser's email and password, and for a one-time code by email if they have
multi-factor authentication on. [Remotes](/docs/extensions/remotes#log-in) covers each way to sign in, tokens included.

`litestream restore` calls [litestream/v1](/docs/contracts/litestream/v1) on the app, which puts its database
back as it was two hours ago ([Point-in-time restore](/docs/restore)).

How a command is named and read:

- **Name:** the contract's name, then the operation. bulkmail/v1's `start` is `bulkmail start`, mail.suppression/v1's
  `check` is `mail suppression check`, remote/v1's `status` is `status`.
- **Flags:** one per field of the operation's input: `--at`, `--email`, `--campaign`.
  - Times take RFC 3339 (`2026-11-10T15:00:00Z`), a local time (`2026-11-10 15:00`) or a duration from now (`-2h`).
  - Lists take `a,b` or a repeated flag.
  - Anything else takes JSON, or `@file` to read it from a file.
- **Whole input:** `--json` takes the whole input as JSON (`@file` reads a file, `-` reads stdin). Flags you also
  give override its fields.
- **Which app:** the one in the current folder, or the one `--remote=<name or URL>` (`-r=<name>`) names. The command
  prints the app it's about to talk to on stderr.
- **Output:** JSON, so you can pipe it to `jq`. A stream prints one JSON line per entry until Ctrl-C.
- **Errors:** if the app doesn't offer the contract, the command says so ("this remote doesn't offer litestream/v1").

In CI, set `P1_TOKEN` to an [API token](/docs/extensions/api-tokens) of the linked app instead of signing in. [Remotes](/docs/extensions/remotes) covers remotes and saved logins.

## From a script: REST

Every operation is an endpoint under `/api/_c/<contract>/`:

```bash
curl -X POST https://myapp.example.com/api/_c/litestream/v1/restore \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"at": "2026-11-10T15:00:00Z"}'
```

`GET /api/_c/remote/v1` is the one fixed path. It answers who you are and lists every contract the app offers.

## From an agent: MCP

An app serves MCP at `/mcp` ([MCP](/docs/extensions/mcp)). Each operation is a tool named after its contract and
operation (`litestream_status`, `litestream_restore`, `remote_status`). Add `https://myapp.example.com/mcp` to an MCP client
and sign in.

## The same checks every way

The command, the endpoint and the tool all call the contract, so each passes the same checks:

- **Token scope:** each operation needs a token scope (`litestream`, `litestream:read`). An API token carries only the
  scopes it was given. A superuser's own sign-in passes all of them.
- **Superuser:** only superusers may call an operation, unless it's public.
- **Hooks:** the same hooks run, in Go and in `pb_hooks` (`onLitestreamRestore`).

## Every command, endpoint and tool

- [CLI reference](/docs/reference/cli): every command of `pocketone`, PocketBase's own included.
- [Extension APIs](/docs/extensions/apis): every contract endpoint.
- [MCP reference](/docs/reference/mcp): every contract tool.

Each [contract page](/docs/contracts) lists its operations all three ways. Each extension page lists the commands
it adds and the contracts it answers.

## Your own commands

An extension can replace a generated command with its own, or add new ones, by providing
[cli.commands/v1](/docs/contracts/cli.commands/v1). [Writing an extension](/docs/writing-an-extension) explains how.
