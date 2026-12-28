package extkit

import "ganigeorgiev.com/pocketbase/pocketbase/core"

const oneCommandKey = "extkit.oneCommand"

// SetOneCommand marks app as started by a command for itself: it serves that command's calls and stops.
func SetOneCommand(app core.App) { app.Store().Set(oneCommandKey, true) }

// OneCommand reports whether a command started app for itself (`pocketone settings list` with no server running). It
// stops within moments, so an extension starts no work of its own there, such as sending queued mail.
func OneCommand(app core.App) bool { on, _ := app.Store().Get(oneCommandKey).(bool); return on }
