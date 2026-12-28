---
title: Files
description: Look at the files in your app's folder on the server, read its logs, and download them.
path: /docs/files
section: Deploy and run
---

# Files

Superusers can look at the app's folder on the server: list its folders, read its code and logs, and download them.
The page never changes a file. To change files, use [`pocketone deploy`](/docs/deploy).

## In the dashboard

Sign in at `https://<your app>/_/` as a superuser and open **Files**. It's in PocketBase's dashboard and in
[Superdash](/docs/superdash).

![Files in PocketBase's dashboard: the app's folders and package.json, with a download button on each but pb_data](dashboard.webp)

Click a folder to open it, and a file to read it as text. A log opens at its end.

![A hook file open as text, with its size and a Download button](file.webp)

The download button on a row downloads that file, or that folder as a ZIP. To download several at once, tick them.

![Files in Superdash with pb_hooks and pb_public ticked, and a Download button under the list](download.webp)

## What each folder allows

| | |
|---|---|
| Code folders such as `pb_hooks`, `pb_migrations`, `pb_pages` and `pb_public`, and the app's `package.json` and similar files | Read and download |
| `logs`, where the host keeps the app's log files (PocketHost and other multisite hosts) | Read and download |
| `pb_data` | Names, sizes and dates. To get the data, [make a backup](/docs/restore). |
| `.env` files (`prod.env` too), and names that start with `.git` or `pocketone.yaml`, in any folder | Listed, can't be opened |

Anything else in the app's folder isn't listed. Symbolic links are listed and never followed. A ZIP leaves out what
can't be opened, and holds up to 1 GB and 50,000 files.

This is `pb_data` in Superdash:

![The pb_data folder in Superdash: the names, sizes and dates of its files, and a note that they can't be opened or downloaded](data-folder.webp)

On a multisite host, each app's Files page shows that app's own folder.

## From the command line

[Link your app](/docs/remote) once, and add `--remote` to run a command on it:

```bash
pocketone files list --path pb_hooks --remote
pocketone files read --path pb_hooks/main.pb.js --remote
pocketone files read --path logs/app.log --offset -65536 --remote   # the last 64 KB
pocketone files download --paths pb_hooks,pb_public --remote        # saves a ZIP in this folder
pocketone files download --paths pb_public/logo.png -o logo.png --remote
```

Without `--remote`, they read the app in the folder you're in.

`list` and `read` print JSON. A long list or file comes in parts: pass `next` from the answer as `--after` for a list,
or as `--offset` for a file.

## From an AI assistant

An assistant connected over [MCP](/docs/mcp) as a superuser has the tools `files_list`, `files_read` and `files_share`.
`files_share` makes a download link that works once, within five minutes, without signing in.

## API tokens

An [API token](/docs/extensions/api-tokens) made by a superuser can read files with the `files:read` scope. Other
accounts can't, whatever their token says.

## Turn it off

In `pocketone.yaml`:

```yaml
files:
  enabled: false
```
