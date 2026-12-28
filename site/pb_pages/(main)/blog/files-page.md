---
title: A Files page in the dashboard
description: PocketOne's dashboards now have a Files page. Superusers can use it to read an app's code and logs on the server, and to download them.
date: 2026-12-27T16:15:40-08:00
author: Ben Allfree
tags: Dashboard, CLI
image: /blog/img/files-page-social.png
---

PocketOne has a new [Files](/docs/files) page that shows your app's folder on the server. It's in PocketBase's dashboard and in [Superdash](/docs/superdash):

![Files in PocketBase's dashboard: the app's folders and package.json, with a download button on each but pb_data](/docs/files/dashboard.webp)

[@boustanihani](https://github.com/boustanihani) asked for it in [a feature request on GitHub](https://github.com/pocketonehq/pocketone/discussions/19). Thank you! `pocketone pull` already copies an app's code to your machine, but you need the CLI and a project folder for that. With the Files page you can check which hooks and migrations are on the server from a browser.

## Reading a file

You click a file to read it as text. This is one of the hooks in a sample shop:

![A hook file open as text, with its size and a Download button](/docs/files/file.webp)

If your app has a `logs` folder, its files are there too, and a log opens at its end. PocketHost keeps each app's logs in that folder.

## Downloading files

Each file has a download button, and a folder downloads as a ZIP. If you tick several files or folders, you get them all in one ZIP:

![Files in Superdash with pb_hooks and pb_public ticked, and a Download button under the list](/docs/files/download.webp)

## What it keeps closed

Only superusers can open the page, and it can't change a file. It lists what's in `pb_data` with sizes and dates, but it doesn't open or download anything in there. It doesn't open `.env` files or `pocketone.yaml` either.

## Using it from the command line

The same operations are commands. After you [link your app](/docs/remote), you add `--remote` to run them on it:

```bash
pocketone files list --path pb_hooks --remote
pocketone files read --path pb_hooks/orders.pb.js --remote
pocketone files download --paths pb_hooks,pb_public --remote
```

The last one saves a ZIP in the folder you're in.

## Using it from an AI assistant

An assistant that's connected to your app over [MCP](/docs/mcp) as a superuser gets three tools. `files_list` and `files_read` do what the commands do, and `files_share` makes a download link that works once, within five minutes.

I didn't write the commands and the tools by hand. Files is a [contract](/docs/contracts/files/v1), which is a Go interface, and PocketOne generates both from it.

The Files page ships in the next PocketOne alpha, and it's on by default. The [Files guide](/docs/files) covers how to turn it off.
