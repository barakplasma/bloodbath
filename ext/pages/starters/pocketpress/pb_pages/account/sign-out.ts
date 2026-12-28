export default {
  get: (ctx) => ctx.res.redirect('/account', 303),
  post(ctx) {
    ctx.session.signOut()
    return ctx.res.redirect('/account/sign-in', { status: 303, flash: "You're signed out." })
  },
} satisfies pages.Handlers
