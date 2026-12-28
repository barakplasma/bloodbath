const { cleanName, wrongName } = require(__hooks + '/pocketpress/comments')
const { finish, goBack, readerOf, sent, wrongPassword } = require(__hooks + '/pocketpress/comments-accounts')

// Opening the link changes nothing: programs that check emails open links too. The form does.
export default {
  load(ctx) {
    ctx.meta('title', 'Finish your account')
    const reader = readerOf(ctx.app, ctx.req.query('token'), 'verification')
    if (!reader) ctx.res.status(400)
    return { reader, email: reader?.email(), name: reader?.getString('name') ?? '', errors: {} }
  },
  post(ctx) {
    const { reader } = ctx.data
    if (!reader) return
    const name = cleanName(sent(ctx, 'name')), password = sent(ctx, 'password')
    const errors = { name: wrongName(name), password: wrongPassword(password) }
    if (errors.name || errors.password) {
      ctx.res.status(400)
      return { errors, name: sent(ctx, 'name') }
    }
    finish(ctx, reader, password, name)
    return goBack(ctx, 'Your account is ready.')
  },
} satisfies pages.Handlers
