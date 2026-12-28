// Asks before a post is deleted.
import { crumb, href } from '../_private/post'
import { find, mayEdit, person, refusal } from '../_private/press'

export default {
  load(ctx) {
    const p = find(ctx, 'posts')
    if (!p && ctx.req.method === 'POST') return { p }
    if (!p || !mayEdit(person(ctx), p)) throw ctx.httpError(404)
    ctx.meta('title', 'Delete post')
    return { p, parents: [crumb, { label: p.title, href: href(p.id) }] }
  },
  post(ctx) {
    const { p } = ctx.data
    if (!p) return ctx.res.redirect(crumb.href, { status: 303, flash: 'That post was gone already.' })
    try {
      ctx.pb().collection('posts').delete(p.id)
    } catch (e) {
      ctx.res.status(400)
      return refusal(e, [])
    }
    return ctx.res.redirect(crumb.href, { status: 303, flash: `Deleted "${p.title}".` })
  },
} satisfies pages.Handlers
