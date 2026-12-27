const { writer } = require(__hooks + '/pocketpress/comments')
const { hasPassword, rightPassword, sent } = require(__hooks + '/pocketpress/comments-accounts')
const { demoMode } = require(__hooks + '/pocketpress/demo')

export default {
  load(ctx) {
    ctx.meta('title', 'Delete your account')
    const me = writer(ctx.auth)
    if (!me || me.staff || demoMode()) return ctx.res.redirect('/account', 303)
    return {
      email: me.account.email(), password: hasPassword(me.account), errors: {},
      count: ctx.app.countRecords('comments', $dbx.hashExp({ reader: me.id })),
    }
  },
  post(ctx) {
    const wrong = ctx.data.password ? rightPassword(ctx, sent(ctx, 'password')) : sent(ctx, 'sure') === 'yes' ? '' : 'Tick the box first.'
    if (wrong) {
      ctx.res.status(400)
      return { errors: { password: wrong } }
    }
    ctx.app.delete(ctx.auth!)
    ctx.session.signOut()
    return ctx.res.redirect('/account/sign-in', { status: 303, flash: 'Your account and your comments are deleted.' })
  },
} satisfies pages.Handlers
