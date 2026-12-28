// Sign-in with GitHub, Google and the like, for the ones set up in the collection users. This goes to the provider, and
// the provider comes back to done.ts.
const { ways } = require(__hooks + '/pocketpress/comments-accounts')

export default {
  get(ctx) {
    const name = ctx.req.query('name')
    if (!ways(ctx.app).providers.some((p: any) => p.name === name)) throw ctx.httpError(404)
    ctx.session.requestOAuth2(name!, { redirectPath: '/account/provider/done' })
  },
} satisfies pages.Handlers
