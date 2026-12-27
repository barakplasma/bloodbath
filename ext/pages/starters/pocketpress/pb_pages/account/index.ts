const { wrongName, cleanName, writer } = require(__hooks + '/pocketpress/comments')
const { hasPassword, linksOf, removeLink, rightPassword, sent, setPassword, wrongPassword } = require(__hooks + '/pocketpress/comments-accounts')
const { take } = require(__hooks + '/pocketpress/comments-limits')
const { demoMode } = require(__hooks + '/pocketpress/demo')

export default {
  load(ctx) {
    const me = writer(ctx.auth)
    if (!me) return ctx.res.redirect('/account/sign-in', 303)
    ctx.meta('title', 'Your account')
    return {
      me, email: me.account.email(), confirmed: me.staff || me.account.verified(), demo: demoMode(), errors: {},
      password: !me.staff && hasPassword(me.account), links: me.staff ? [] : linksOf(ctx.app, me.account), said: ctx.req.method === 'GET' ? ctx.flash() : '',
    }
  },
  post(ctx) {
    const { me } = ctx.data, { app } = ctx, reader = me.account
    if (me.staff || ctx.data.demo) throw ctx.httpError(403)
    const again = (errors: any, status = 400) => (ctx.res.status(status), { errors })
    const done = (flash: string) => ctx.res.redirect('/account', { status: 303, flash })
    if (sent(ctx, 'action') === 'name') {
      const name = cleanName(sent(ctx, 'name')), wrong = wrongName(name)
      if (wrong) return { ...again({ name: wrong }), typed: sent(ctx, 'name') }
      if (name === me.name) return done('Saved.')
      if (take(app, [['name', me.id]])) return again({ name: 'You changed it a few times already. Try again tomorrow.' }, 429)
      reader.set('name', name)
      app.save(reader)
      return done('Saved. Your comments have the new name.')
    }
    if (sent(ctx, 'action') === 'password') {
      const password = sent(ctx, 'password')
      const old = rightPassword(ctx, sent(ctx, 'old'))
      if (old) return again({ old })
      const wrong = wrongPassword(password)
      if (wrong) return again({ password: wrong })
      setPassword(reader, password)
      app.save(reader)
      ctx.session.signIn(reader) // the new password signed every browser out
      return done('Your password is changed. Every other browser is signed out, and API tokens and connected apps ended.')
    }
    const [, link] = /^unlink:(\w+)$/.exec(sent(ctx, 'action')) ?? []
    if (link) {
      const label = removeLink(app, me.id, link)
      return done(label ? `You can't sign in with ${label} any more.` : "That wasn't removed. It's gone already, or it's the only way into your account.")
    }
    throw ctx.httpError(400)
  },
} satisfies pages.Handlers
