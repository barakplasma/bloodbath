---
title: Remote commands now say which app they're for
description: PocketOne's remote commands now print the app they're about to contact. The link command asks before it replaces an app's address, and pull stops before it overwrites files you edited.
date: 2026-12-27
author: Ben Allfree
tags: CLI, deploying
image: /blog/img/remote-commands-social.png
---

I wanted to know how `pocketone remote` picks its app, and how to tell which commands run on my machine and which ones run on the app I linked. This post explains both, and it covers three changes I made to those commands.

## How a command picks its app

`pocketone link` saves an app's address in your project under the name `default`, and it signs you in:

```bash
pocketone link https://myapp.example.com
```

`deploy`, `dev`, `pull`, `logs`, `restart` and the commands under `pocketone remote` contact that app. `serve`, `migrate` and `superuser` work on the app in your folder.

If you have a second app, you link it under its own name and give that name to a command:

```bash
pocketone link https://staging.example.com --name staging
pocketone deploy staging
pocketone remote status --remote staging
```

## The target line

Each command that contacts a linked app now prints the app's name and address first, along with the account you're signed in as:

![The terminal shows pocketone remote vacuum status and pocketone restart. Each one prints the app's name, its address and admin@example.com before its own output](/blog/img/remote-target.webp)

The line goes to stderr, so you can still pipe the JSON output to `jq`.

## Linking a second app

`link` used to replace the address of the `default` app without asking, and your next `deploy` went to the new app. It now asks first:

![The terminal shows pocketone link with a second app's address. It asks whether to point default at the new address, the answer is n, and nothing changes](/blog/img/remote-link.webp)

In a script, `link` stops with an error because nobody can answer. The `--yes` flag replaces the address without the question.

## Pulling over edited files

`pull` used to overwrite files you had edited. It now compares your files with the app's first. If it would overwrite one you edited, it lists the file and downloads nothing:

![The terminal shows pocketone pull. It lists pb_hooks/orders.pb.js as a file that differs here and says nothing was pulled](/blog/img/remote-pull.webp)

The `--force` flag overwrites your copy. A script that pulls into a fresh checkout needs `--force` if the files there differ from the app's, because a fresh checkout has no record of your last pull.

You can also name the paths you want, as in `pocketone pull pb_hooks`.

These changes ship in the next PocketOne alpha. The docs for these commands are [Remote CLI](/docs/remote) and [Deploy](/docs/deploy).
