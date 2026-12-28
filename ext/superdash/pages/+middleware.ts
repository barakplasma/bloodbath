// Every page of the dashboard passes here: a folder's pages are for the accounts it allows, by default superusers. Only
// Superdash has this file; the app can't replace it.
import { optionsOf, allowed, declare } from './_private/superdash'

export default (ctx: pages.Context, next: () => any) => {
  const file = ctx.route.file
  // the home page, "not found" and what PocketBase's dashboard asks for are for everyone signed in
  if (!/^(index|classic|\+404)\.\w+$/.test(file) && !allowed(optionsOf(ctx, file.split('/')[0]), ctx)) {
    throw ctx.httpError(404)
  }
  const wrong = declare(ctx)
  if (wrong && ctx.auth!.isSuperuser() && !file.startsWith('classic.')) throw ctx.httpError(409, wrong)
  return next()
}
