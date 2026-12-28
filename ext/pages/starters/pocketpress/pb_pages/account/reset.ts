const { finish, goBack, linksOf, readerOf, sent, wrongPassword } = require(__hooks + '/pocketpress/comments-accounts')

export default {
  load(ctx) {
    ctx.meta('title', 'New password')
    const reader = readerOf(ctx.app, ctx.req.query('token'), 'passwordReset')
    if (!reader) ctx.res.status(400)
    return { reader, email: reader?.email(), links: reader ? linksOf(ctx.app, reader).map((l: any) => l.label) : [], errors: {} }
  },
  post(ctx) {
    const { reader } = ctx.data, password = sent(ctx, 'password')
    if (!reader) return
    const wrong = wrongPassword(password)
    if (wrong) {
      ctx.res.status(400)
      return { errors: { password: wrong } }
    }
    finish(ctx, reader, password)
    return goBack(ctx, 'Your new password is set.')
  },
} satisfies pages.Handlers
