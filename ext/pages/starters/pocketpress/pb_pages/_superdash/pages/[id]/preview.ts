// Goes to the preview of a page, which works without signing in for an hour.
import { find } from '../../posts/_private/press'

export const get = (ctx: pages.Context) => {
  const p = find(ctx, 'pages') // a 404 for one that is gone
  if (!p) throw ctx.httpError(404)
  return ctx.res.redirect(require(__hooks + '/pocketpress/preview').previewLink(ctx.app, 'pages', p.id), 303)
}
