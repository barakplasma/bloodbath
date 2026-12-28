# Files changelog

Changes to `ext/files`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).

## Unreleased

## 0.0.1 (2026-12-27)

### Added

- **Files (new).** Superusers can look at the app's folder on the server: list folders, read code and logs as text, and download files, or folders as a ZIP. It's read-only. `pb_data` shows names and sizes. There's a **Files** page in PocketBase's dashboard and in Superdash, `pocketone files` on the command line, and MCP tools.

