# Roles changelog

Changes to `ext/roles`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).

## Unreleased

## 0.0.1 (2026-12-27)

### Added

- Roles for an app's accounts. A role is a name, such as Editor, and the [scopes](../scopes/README.md) it gives. Superusers make roles and give them to people. `$roles.define` in a migration starts an app with some.
- Screens for roles, and for who has which, in both dashboards: Settings > Extensions > Roles in PocketBase's, and Settings > Access in Superdash.

