---
owners: ["@benallfree"]
version: 0.0.1
title: "Files"
group: binary
summary: "Superusers read and download the app's code and logs on the server, from both dashboards, the command line and MCP. It never changes a file."
---

# Files

> Walkthrough for app owners: [Files](docs/index.md). This page is the technical reference.

An app's superusers look at the files in its folder on the server. It lists folders, reads text files, and downloads
one file as it is, or several and folders as a ZIP. It never writes.

It provides the [files/v1](../contracts/files/v1/README.md) contract. Its pages in PocketBase's dashboard
(`/_/#/files`) and in [Superdash](../superdash/README.md) (`/_/files/`) both call it.

## Install

It's built into `pocketone` and on in every app: a member of the [standard set](../standard/README.md), so a Go build
made with `standard.New()` has it too. To add it to a build without the standard set:

```go
extkit.Setup(app, []extkit.Extension{files.New()}, nil, nil)
```

The module is `pocketone.dev/ext/files`.

## Configure

It has no settings. To turn it off on a single app, in `pocketone.yaml`:

```yaml
files:
  enabled: false
```

On a multisite host that doesn't reach the instances: an instance sets `extensions.files.enabled: false` (or pocker's
`isolate_config` does, for every instance).

## Use

[files/v1](../contracts/files/v1/README.md) has the operations and their limits.

### Access

Superusers, and API tokens a superuser owns that hold `files:read`. Giving the scope to another account in **Settings >
Access** doesn't let it in. A download link needs no sign-in: it works once, for five minutes, only while the superuser
who made it is still one with the same password, and only from the addresses in **Superuser IPs** if the app has that list.

### Which files

The app's folder is the one [instance.fs/v1](../contracts/instance/fs/v1/README.md) names, or the one the data folder is
in. In it:

- **Read and download:** the code folders and files a deploy may replace (`instance.fs/v1`'s `IsReachable`), and `logs`.
- **Names, sizes and dates only:** the data folder, whatever its name, and names that start with `pb_data`, in any folder.
- **Listed, never opened:** names that start with `.env`, `.git`, `pocketone.yaml` or `pocketone.yml` or end with `.env`,
  in any folder, and hard links to the app's databases or its own `.env`.
- **Left out:** everything else, `pb_cache` included.

Upper and lower case count as the same in these names. A copy of a database or a secret under an ordinary name, such as
`pb_public/copy.db`, is an ordinary file, as it is to the web server. So is a hard link to an uploaded file.

### Reading and sending

- Files are opened through Go's `os.Root`, one folder at a time. Symbolic links aren't followed. Named pipes, sockets and
  devices aren't opened.
- File contents go to a browser as JSON text or as an attachment (`Content-Disposition: attachment`, `nosniff`, and a
  sandboxing `Content-Security-Policy`).
- A list is read in parts (200 entries by default, at most 1000), without holding a large folder in memory.
- A ZIP is written as it's sent. At most two are sent at once per app; it holds up to 1 GiB, 50,000
  files and folders 64 deep, and leaves out what can't be opened.

## Integrations

| Extension | How they fit |
|---|---|
| [Superdash](../superdash/README.md) | Shows the Files page (superdash.pages/v1). |
| [MCP](../mcp/README.md) | Tools `files_list`, `files_read` and `files_share`. |
| [Remotes](../remotes/README.md) | `pocketone files list`, `read`, `download` and `share`, on the app in the folder or a linked one (`--remote`). |
| [Multisite](../multisite/README.md) | Every instance shows its own folder. |

A host can provide `files/v1` itself, and this extension's pages then use that one.

## Example

A PocketBase app with the Files page.

```go
// Command example is a PocketBase app with the Files page. Run `go run . superuser upsert you@example.com <password>`,
// then `go run . serve`, and open Files in the dashboard at http://127.0.0.1:8090/_/.
package main

import (
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase"

	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/files"
)

func main() {
	app := pocketbase.New()
	if _, err := extkit.Setup(app, []extkit.Extension{files.New()}, nil, nil); err != nil {
		log.Fatal(err)
	}
	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
```

## License

MIT
