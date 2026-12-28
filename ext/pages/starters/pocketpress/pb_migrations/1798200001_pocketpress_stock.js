/// <reference path="../types.d.ts" />

// What a new site starts with: a few posts, pages and pictures (pb_hooks/pocketpress/seed/). This runs once, so what you
// delete stays deleted.
migrate(
  (app) => {
    require(`${__hooks}/pocketpress/seed`).loadStock(app)

    // the name in the dashboard, unless the app has one: "Acme" is PocketBase's default
    const settings = app.settings()
    if (settings.meta.appName === 'Acme') {
      settings.meta.appName = 'PocketPress'
      app.save(settings)
    }
  },
  () => {}, // the migration before this one removes the collections, with everything in them
)
