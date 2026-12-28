# Remotes changelog

Changes to `ext/remotes`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).
Sections named after a PocketOne release are from before extensions had versions of their own.

## Unreleased

## 0.2.0 (2026-12-27)

### Upgrading

- In a Go build without the standard set, call `clicmdv1.Mount(app, app.RootCmd)` after `extkit.Setup` to get the `link`, `unlink`, `login`, `logout` and `whoami` commands.
- `pocketone remote ...` is gone. Drop the word `remote` and add `--remote`, or `--remote=prod` in place of `-r prod`: `pocketone remote vacuum status -r prod` is `pocketone vacuum status --remote=prod`. The old command prints the new form and stops.
- `remote add prod <url>` is `link <url> --name prod`, `remote list` is `link`, `remote default prod` is `link --default prod`, `remote rm prod` is `unlink prod`, and `remote whoami prod` is `whoami --remote=prod`.
- `pocketone login` and `pocketone logout` without a name are for the app in this folder. For the default remote, name it.
- `pocketone link` no longer points a remote at another app without asking. In a script that does that, pass `--yes`.

### Added

- Commands run on the app in the current folder unless you pass `--remote`. They use the server running there, or start the app for the one command. It needs a login: creating the first superuser while `pocketone serve` runs in a terminal signs the commands in through your browser, and otherwise the first command asks.
- `.pocketbase/remotes.local.json` holds remotes for this machine only, merged over `remotes.json`. `serve` keeps its own address there as `__local__` and adds the file to `.pocketbase/.gitignore`.

### Changed

- `pocketone link <url>` asks before it changes the URL of a remote you already have (`default`, unless you pass `--name`). Without a terminal it stops; `--yes` skips the question.
- Commands that call an app print which one, and who you're signed in as, on stderr: `→ prod  https://myapp.example.com (admin@example.com)`.

## 0.1.2 (2026-12-24)

### Added

- `login`, `link` and `clone` sign in a superuser with multi-factor authentication on: after the email and password, they ask for the one-time code PocketBase emails. When the app can't email one (one-time passwords are off for `_superusers`, or mail isn't set up), the message says how to use a token instead.

## 0.1.1 (2026-12-20)

### Fixed

- A panic during a remote/v1 restart is logged instead of stopping the process.
- A remote/v1 restart waits for a deploy commit in flight, and no commit starts while the app restarts. Before, it could cut a commit off mid-apply.

## 0.1.0 (2026-11-24)

### Upgrading

- Per-remote token variables (`P1_TOKEN_<NAME>`, such as `P1_TOKEN_STAGING`) are no longer read: `P1_TOKEN` is the only variable, and it overrides the saved login for whatever remote the command uses. Rename `P1_TOKEN_<NAME>` to `P1_TOKEN`, set per job or per command (`P1_TOKEN=... pocketone deploy staging`). `remoteclient.EnvToken` takes no remote name.

## 0.0.2 (2026-11-21)

### Added

- `link` and `login` sign in with a superuser's email and password when the remote has no OAuth server (stock PocketBase, such as an app a multisite host runs in Docker): the password isn't echoed, and the session is swapped for a 30-day token (PocketBase's impersonate). A pasted token still works at the same prompt.

### Fixed

- `--token-stdin` at a terminal says "Paste the token:" instead of waiting silently.

## PocketOne v0.0.1-alpha.6 (2026-11-16)

### Upgrading

- `login` and `link` no longer take a password: `--email`, `--password`, `--collection` and `POCKETONE_PASSWORD` are gone. Sign in through the browser (`--device` on a machine without one), or pass an API token with `--token`, `--token-stdin` or `P1_TOKEN`. A saved login made with a password keeps working; `logout` no longer revokes its token, so delete it in the dashboard.
