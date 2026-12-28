# Deploy changelog

Changes to `ext/deploy`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).
Sections named after a PocketOne release are from before extensions had versions of their own.

## Unreleased

## 0.3.0 (2026-12-27)

### Upgrading

- In a Go build without the standard set, call `clicmdv1.Mount(app, app.RootCmd)` after `extkit.Setup` to get the deploy commands.
- `pocketone logs` and `pocketone restart` are for the app in this folder. For the linked app, pass `--remote`, or `--remote=prod` instead of `prod`.
- `pocketone pull` stops when it would overwrite files you edited here. In a script, or in a fresh checkout whose files differ from the app's, pass `--force` to overwrite them as before.
- If your app runs with `--dir` set to a name that starts with `pb_`: stop `dev`, upgrade `pocketone` on your computer, then upgrade the server. An older `dev` that's running when the server is upgraded can delete the copy of that folder in your project.

### Changed

- `deploy`, `dev` and `pull` take `--remote=<name>` as well as the name.
- `pocketone pull` lists the files you edited since your last deploy, pull or `dev` and downloads nothing when it would overwrite them. `--force` overwrites them, and `--dry-run` marks them.
- `deploy`, `dev`, `pull`, `logs` and `restart` print the app they're about to talk to, and who you're signed in as, on stderr: `→ prod  https://myapp.example.com (admin@example.com)`.
- A deploy that would leave less than 512 MB free on the server's disk (5% of the disk, if that's less) is refused with an error that says how much space it needs and how much is free. Nothing is stored and the app stays as it was.
- The deploy cache (`pb_cache/deploy`) no longer holds a second copy of the deployed files. It keeps up to 100 MB of the files recent deploys replaced or deleted, oldest dropped first; before, it kept every file of the last 10 deploys, whatever their size. Older caches shrink when the app starts or at its next deploy.
- A deploy no longer needs space for a second copy of its uploads while it's applied.
- For hosts that build their own deploy API: `API.Sweep` deletes the uploads an instance's abandoned deploys left. Call it for each instance when the host starts.

### Fixed

- A deploy changes only the app's code folders, also when the app changes its own folders while the deploy is applied. A deploy that can't go on because of that undoes its changes and answers 409.
- `deploy`, `dev` and the files API answer 409 and name the path when the app changes a file or folder while they read it. Before, they answered 500.
- A deploy of files more than 100 folders deep is refused. When the app has folders that deep itself, deploys and recursive file listings answer 409.
- The files API answers 400 to a download of something that's neither a file nor a folder.
- On a Pocker or Docker host, a request that comes in while a deploy changes the files of an app that isn't running waits for the deploy.
- Deploy leaves the app's data folder alone when `--dir` gives it another name that starts with `pb_`, and on disks that ignore upper and lower case. Before, a deploy to an app started with `--dir=pb_prod` handled that folder as code and could delete the database.
- `deploy`, `dev` and `pull` leave a data folder in your project alone, whatever its name: a folder with `data.db` and `auxiliary.db` in it is never sent, overwritten or deleted.
- `pocketone deploy` stops, with `--force` too, when the server runs an older version that would delete its data folder. Upgrade the server first.
- `deploy` leaves out the data folder of a package linked into `node_modules`.
- An upload to the files API stops when a symbolic link is in the place of its temporary file.
- When the app's data folder can't be read, the deploy API answers 503.
- `pocketone pull pb_hooks` pulls that path from the default remote. Before, it failed looking for a remote named `pb_hooks`.
- Uploads of a deploy that failed or was never finished are deleted 30 minutes after the app's last upload. Before, they stayed until a later deploy succeeded, or for good when the app's first deploy failed.
- An uploaded file damaged on the server's disk is uploaded again, instead of failing every deploy that needs it.

## 0.2.3 (2026-12-24)

### Fixed

- `clone` no longer shows a superuser's password on screen as you type it.

## 0.2.2 (2026-12-20)

### Fixed

- A panic on one of its background goroutines is logged (`background panic recovered`) instead of stopping the process.
- On a single app, a deploy commit that starts during the second before the app restarts finishes before the restart, and no commit starts while the app restarts. Before, the restart cut it off mid-apply and the next commit deleted its backup copies.
- A deployed file that changed before the deploy's copy was kept (so its content no longer matched the manifest) no longer leaves a manifest claiming a copy that isn't there: keeping the manifest fails with a warning in the log naming the file, and the next deploy uploads it again.
- `dev` no longer overwrites or deletes a file that changed on the server between its check and its upload: the upload says what it was based on, the server refuses changed files, and `dev` syncs again, saving the server's copy aside as a conflict (or pulling it, when the file was deleted here).

## 0.2.1 (2026-11-24)

### Fixed

- A deploy whose runtime can't say whether the instance is running fails with that error, instead of applying the files without the restart it asked for.

## 0.2.0 (2026-11-21)

### Upgrading

1. The deploy API's file routes and `pocketone pull` no longer reach `pb_data`, powered off or not. Move data with the PocketBase API, backups (restore/v1), or by copying the folder on the server.
2. Deploys are no longer recorded. The `_deploy_deploys` collection and its rows are deleted on the first start, by the extension's migration; export them first if you want to keep them.
3. `pocketone deploy` no longer takes `--commit` or `-m`/`--message` (they only fed the deploy record): remove them from scripts and CI.

### Added

- `pocketone clone <url> [dir]` starts a local project from a running app: makes the folder, adds the app as the default remote, signs in like `link`, and pulls its code. Then `pocketone dev`.
- `pocketone pull` with no paths also downloads the lockfile (`bun.lock`, `bun.lockb`) and `patches/`.
- `pocketone deploy` stops when files changed on the remote since your last deploy, pull or dev (an edit made on the server, a migration the dashboard wrote), lists them, and deploys nothing; `--force` overwrites them. Deploy and pull now keep the same record `dev` does (`.pocketone/sync.json`). A project with no record of the remote yet (a fresh checkout, CI) deploys as before.

### Changed

- `pull`, `clone` and `dev` download in bundles: the tree once (`GET /tree?deep=1`, every folder in one answer) and the files that differ in one `POST /files/bundle` per 32 MB, instead of one request per folder and per file, so a pull no longer trips a proxy's rate limit (Cloudflare's on PocketHost). Files already the same aren't downloaded, and `pull` saves the deploy base from the same tree. Older servers are pulled file by file as before.
- The deploy API gets the instance's folder, writers' lock and restart from the new instance.fs/v1 contract, and provides it on a single app (the app's own folder). Its code-path rules moved there too.
- File routes (`/files`, `/files/raw`) and `pull` never reach `pb_data`.
- The upload store moves from `.pb_deploy/` to `pb_cache/deploy/` (PocketOne's folder for disposable files). Deploys still upload only what changed (files already in the app's folder count); the old `.pb_deploy/` folder can be deleted.

### Fixed

- A deploy no longer deletes the app's `pb_cache` folder (extensions' caches, such as ext/cache's disk tier), and the file routes no longer reach it: `pb_cache` was counted as code on the server.

### Removed

- Deploy history: the `_deploy_deploys` collection, the commit response's `deployId`, and `Backend.RecordDeploy` (a host's backend now only finds the instance and authenticates).

## 0.1.0 (2026-11-18)

### Upgrading

1. Deploy history is renamed from `_deploys` to `_deploy_deploys` (its id, `pbc_deploys`, stays) on the first start, by the extension's migration. Code that reads it by name switches to `_deploy_deploys`, or to the id.

### Changed

- Deploy history is the `_deploy_deploys` collection, following the `_<extension>_<table>` rule; an extension migration renames it.
- `deploy`, `dev` and the deploy set never include `pb_cache` (extensions' disposable files), like `pb_data`.

## 0.0.2 (2026-11-17)

### Changed

- `pocketone pull` also fetches `pb_templates` by default (ejected page templates, ext/templates). `deploy` and `dev` already sync it with the other `pb_*` folders.

## PocketOne v0.0.1-alpha.2 (2026-11-16)

### Changed

- Two-way `pocketone dev` sync, and a deploy never restarts the app on its own (`deploy --restart`, `POST /restart`, or `r` in dev).
