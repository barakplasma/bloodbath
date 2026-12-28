// Goes to the preview of a post, which works without signing in for an hour.
import { find } from '../_private/press'

export const get = (ctx: pages.Context) => {
  const p = find(ctx, 'posts') // only one this account may see
  if (!p) throw ctx.httpError(404)
  return ctx.res.redirect(require(__hooks + '/pocketpress/preview').previewLink(ctx.app, 'posts', p.id), 303)
}
