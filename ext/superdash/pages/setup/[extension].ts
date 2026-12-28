// Leads to the page where an extension is set up. Links to #/settings/extensions/<name> come here (../_private/ui.tsx).
import { settingsPage } from '../_private/settings'

export const get = (ctx: pages.Context) => {
  const page = settingsPage(ctx, ctx.params.extension)
  if (!page) throw ctx.httpError(404)
  return ctx.res.redirect(page)
}
