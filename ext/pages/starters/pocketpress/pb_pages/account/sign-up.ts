const { openings, rememberPost, sent, signUp } = require(__hooks + '/pocketpress/comments-accounts')

export default {
  load(ctx) {
    ctx.meta('title', 'Make an account')
    if (ctx.req.method === 'GET') rememberPost(ctx)
    return { ...openings(ctx.app), typed: '' }
  },
  post(ctx) {
    const typed = sent(ctx, 'email').trim()
    const { problem, status } = signUp(ctx, typed)
    if (problem) ctx.res.status(status)
    return { problem, typed, sent: !problem }
  },
} satisfies pages.Handlers
