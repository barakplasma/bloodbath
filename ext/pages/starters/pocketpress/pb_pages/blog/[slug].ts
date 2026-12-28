import { describePost } from '../_private/describe'
const { findPost, addresses } = require(__hooks + '/pocketpress/site')
const { cannot, commentsOf, commentsOn, takesComments, writer } = require(__hooks + '/pocketpress/comments')
const { openings, sent } = require(__hooks + '/pocketpress/comments-accounts')
const { demoMode } = require(__hooks + '/pocketpress/demo')
const { readerLogin } = require(__hooks + '/pocketpress/comments-demo')

/** What the comments under the post need, or null when the site has none. */
function commentsFor(ctx: pages.Context, post: core.Record) {
  const { app, auth } = ctx
  if (!commentsOn(app)) return null
  const me = writer(auth), open = takesComments(app, post)
  return {
    ...commentsOf(app, post, auth, ctx.req.query('comments')), me, open, cannot: me ? cannot(auth) : '', typed: '',
    first: me && !me.staff && !app.countRecords('comments', $dbx.hashExp({ reader: me.id, state: 'shown' })),
    openings: open && !me && openings(app).any, login: demoMode() ? readerLogin : null,
    said: ctx.req.method === 'GET' ? ctx.flash() : '',
  }
}

export default {
  load(ctx) {
    const post = findPost(ctx.app, ctx.params.slug)
    if (!post) throw ctx.httpError(404)
    describePost(ctx, post)
    if (ctx.auth) ctx.res.header('Cache-Control', 'private, no-store')
    return { post, comments: commentsFor(ctx, post) }
  },
  // Saved through the API as the signed-in account, so its rules and pb_hooks/comments.pb.ts decide.
  post(ctx) {
    const { post, comments } = ctx.data, here = `/blog/${ctx.params.slug}`
    if (!comments) throw ctx.httpError(404)
    if (!comments.me) return ctx.res.redirect(`/account/sign-in?next=${here}`, 303)
    const own = ctx.pb().collection('comments'), id = sent(ctx, 'delete')
    try {
      if (id) {
        if (comments.list.some((c: any) => c.id === id && !c.mine)) throw ctx.httpError(403)
        own.delete(id)
        return ctx.res.redirect(`${here}#comments`, { status: 303, flash: 'Your comment is deleted.' })
      }
      const saved = own.create({ post: post.id, body: sent(ctx, 'body') })
      const said = saved.state === 'waiting' ? 'Thank you. Your comment is here for everyone once someone approves it.' : 'Your comment is here.'
      return ctx.res.redirect(`${here}?comments=last#comments`, { status: 303, flash: said })
    } catch (e: any) {
      if (!e.response) throw e
      ctx.res.status(e.status)
      const { data = {}, message } = e.response
      return { comments: { ...comments, typed: sent(ctx, 'body'), problem: id ? 'That comment is gone already.' : data.body?.message ?? data.post?.message ?? message } }
    }
  },
  sitemap: ({ app }) => addresses(app, 'posts'),
} satisfies pages.Handlers
