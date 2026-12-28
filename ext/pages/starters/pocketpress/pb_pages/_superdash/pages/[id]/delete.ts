// Asks before a page is deleted.
import { crumb, href } from '../_private/page'
import { find, refusal, sent, site } from '../../posts/_private/press'

export default {
  load(ctx) {
    const p = find(ctx, 'pages')
    if (!p && ctx.req.method === 'POST') return { p }
    if (!p) throw ctx.httpError(404)
    ctx.meta('title', 'Delete page')
    return { p, home: site(ctx).home === p.id, parents: [crumb, { label: p.title, href: href(p.id) }] }
  },
  post(ctx) {
    const { p, home } = ctx.data
    if (!p) return ctx.res.redirect(crumb.href, { status: 303, flash: 'That page was gone already.' })
    if (home && sent(ctx, 'home') !== '1') { // it became the home page after this was asked, or nothing was asked
      ctx.res.status(400)
      return { problem: "This wasn't deleted: it's the home page. Read what happens below first." }
    }
    try {
      ctx.pb().collection('pages').delete(p.id) // PocketBase takes it out of site.home
    } catch (e) {
      ctx.res.status(400)
      return refusal(e, [])
    }
    return ctx.res.redirect(crumb.href, { status: 303, flash: `Deleted "${p.title}".` + (home ? ' The home page is the blog now.' : '') })
  },
} satisfies pages.Handlers
