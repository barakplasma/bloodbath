const { wrongName } = require(__hooks + '/pocketpress/comments')
const { goBack } = require(__hooks + '/pocketpress/comments-accounts')

export default {
  get(ctx) {
    try {
      ctx.session.signInWithOAuth2(ctx.req.query('state') ?? '', ctx.req.query('code') ?? '')
    } catch (e: any) {
      const why = e.status === 403 || e.status === 429 ? e.message : "That sign-in didn't work. Try again."
      return ctx.res.redirect('/account/sign-in', { status: 303, flash: why })
    }
    if (wrongName(ctx.auth!.getString('name'))) return ctx.res.redirect('/account', { status: 303, flash: 'Choose a name first: everyone sees it beside your comments.' })
    return goBack(ctx)
  },
} satisfies pages.Handlers
