---
title: Remote commands now say which app they're for
description: PocketOne's commands run on the app in your folder, or on a linked app with --remote, and print which one. Commands that delete data on a linked app ask first, and pull stops before it overwrites files you edited.
date: 2026-12-27T09:31:50-08:00
author: Ben Allfree
tags: CLI, deploying
image: /blog/img/remote-commands-social.png
---

I wanted to know how `pocketone remote` picked its app, and how to tell which commands ran on my machine and which ones ran on the app I linked. That wasn't clear from the commands themselves, so I changed them. This post covers how they work now.

## How a command picks its app

A command runs on the app in your folder. If you add `--remote`, it runs on an app you linked:

```bash
pocketone vacuum status            # the app in this folder
pocketone vacuum status --remote   # the app you linked
```

You link an app once. That saves its address in your project under the name `default` and signs you in:

```bash
pocketone link https://myapp.example.com
```

If you have a second app, you link it under its own name and give that name to a command:

```bash
pocketone link https://staging.example.com --name staging
pocketone deploy staging
pocketone vacuum status --remote=staging
```

`deploy`, `dev` and `pull` always use a linked app, so they don't need `--remote`. `serve`, `migrate` and `superuser` always use the app in your folder.

`pocketone remote` is gone. You drop the word `remote` and add `--remote`, so `pocketone remote vacuum status` is now `pocketone vacuum status --remote`. `logs` and `restart` used to go to the linked app, and now they need `--remote` for that too.

## Running a command on the app in your folder

If `pocketone serve` is running, the command uses that server. If it isn't, the command starts the app, does its work and stops the app again. `logs`, `restart` and `bulkmail start` need a server that's already running.

The app in your folder needs a sign-in like any other app, so your hooks can see which superuser made a change. PocketOne saves it under the name `__local__`.

You can also be in a folder inside the app, such as `pb_hooks`. The command finds the app above it and prints which folder it used.

## The target line

Each of these commands prints the app's name and address first, along with the account you're signed in as:

![The terminal shows pocketone vacuum status, which prints __local__ and a 127.0.0.1 address, and then the same command with --remote, which prints default and the linked app's address](/blog/img/remote-target.webp)

The line goes to stderr, so you can still pipe the JSON output to `jq`.

## Commands that delete data

Some commands delete data or can't be taken back, such as `litestream restore`, `bulkmail start` and `billing refund`. With `--remote` they name the app and ask before they run:

![The terminal shows pocketone litestream restore with --remote. It asks whether to run it on the default app, the answer is n, and nothing was run](/blog/img/remote-confirm.webp)

A script needs `--yes`, because nobody can answer there and the command stops without it.

## Linking a second app

`link` used to replace the address of the `default` app without asking, and your next `deploy` went to the new app. It now asks first:

![The terminal shows pocketone link with a second app's address. It asks whether to point default at the new address, the answer is n, and nothing changes](/blog/img/remote-link.webp)

In a script, `link` stops with an error because nobody can answer. The `--yes` flag replaces the address without the question.

## Pulling over edited files

`pull` used to overwrite files you had edited. It now compares your files with the app's first. If it would overwrite one you edited, it lists the file and downloads nothing:

![The terminal shows pocketone pull. It lists pb_hooks/orders.pb.js as a file that differs here and says nothing was pulled](/blog/img/remote-pull.webp)

The `--force` flag overwrites your copy. A script that pulls into a fresh checkout needs `--force` if the files there differ from the app's, because a fresh checkout has no record of your last pull.

You can also name the paths you want, as in `pocketone pull pb_hooks`.

These changes are in PocketOne v0.0.1-alpha.18. The docs for these commands are [Remote CLI](/docs/remote) and [Deploy](/docs/deploy).
