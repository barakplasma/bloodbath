// What the Roles screen in PocketBase's dashboard needs from here: whose accounts can sign in. Coming here has the app's
// pages declare their scopes too, as every page does (../+middleware.ts).

export default {
  get(ctx) {
    const { signsIn } = ctx.req.event.get('superdash')
    const signIn = ctx.pb().collections.getFullList({ sort: 'name' }).filter((c: any) => c.type === 'auth' && c.name !== '_superusers' && signsIn(ctx.app.findCollectionByNameOrId(c.id))).map((c: any) => c.name)
    return ctx.res.json({ signIn })
  },
} satisfies pages.Handlers
