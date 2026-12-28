# Edge changelog

Changes to `ext/edge`, newest first. A user-visible change adds its line under `## Unreleased` in the same
commit. Each PocketOne release raises this extension's `version:` when there's something under `## Unreleased` and
renames the section to that version ([Changelogs](../../docs/extensions.md#changelogs)).

## Unreleased

## 0.0.4 (2026-12-27)

### Added

- `edge.Traffic` counts and samples the requests that enter an edge (Go). [Mothership](../mothership/README.md)'s client uses it and reports them.

### Fixed

- `edge.WithMark` on a context that has a Mark returns that Mark. Two wrappers around the same request, such as Server-Timing and the traffic counts, used to hide the forward from the outer one.

## 0.0.3 (2026-12-20)

### Fixed

- A panic on one of its background goroutines is logged (`background panic recovered`) instead of stopping the process, which on a multisite host stopped every instance.

## 0.0.2 (2026-11-21)

### Fixed

- A request held for an owner edge that restarted goes through once the owner answers its health check. Each check used to time out after the retry interval (250 ms), shorter than a fresh connection to a far edge takes, so an entry edge far from a restarted owner held every request for it until it was restarted itself.

