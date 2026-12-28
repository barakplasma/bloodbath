const { commentsOn, writer } = require(__hooks + '/pocketpress/comments')
const { goBack, openings, rememberPost, sent, signIn, ways } = require(__hooks + '/pocketpress/comments-accounts')
const { demoMode } = require(__hooks + '/pocketpress/demo')
const { readerLogin } = require(__hooks + '/pocketpress/comments-demo')

export default {
  load(ctx) {
    ctx.meta('title', 'Sign in')
    if (ctx.req.method === 'GET') {
      rememberPost(ctx)
      if (writer(ctx.auth)) return goBack(ctx)
    }
    return { ...ways(ctx.app), on: commentsOn(ctx.app), open: openings(ctx.app).any, email: '', login: demoMode() ? readerLogin : null, said: ctx.req.method === 'GET' ? ctx.flash() : '' }
  },
  post(ctx) {
    const email = sent(ctx, 'email').trim()
    const { problem, status } = signIn(ctx, email, sent(ctx, 'password'))
    if (!problem) return goBack(ctx)
    ctx.res.status(status)
    return { problem, email }
  },
} satisfies pages.Handlers
