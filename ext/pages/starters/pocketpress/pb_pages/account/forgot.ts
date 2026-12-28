const { forgot, mailReady, sent } = require(__hooks + '/pocketpress/comments-accounts')

export default {
  load(ctx) {
    ctx.meta('title', 'New password')
    return { ready: mailReady(ctx.app), typed: '' }
  },
  post(ctx) {
    const typed = sent(ctx, 'email').trim()
    const { problem, status } = forgot(ctx, typed)
    if (problem) ctx.res.status(status)
    return { problem, typed, sent: !problem }
  },
} satisfies pages.Handlers
