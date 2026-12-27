// What the Comments pages share. The state is saved through ctx.pb(), as the signed-in account. Readers' accounts aren't
// open to the staff, so their names and blocks come from pb_hooks/pocketpress/comments.ts, after the folder's scope.
const notices = require(__hooks + '/pocketpress/comments-notices')

export const home = '/_/comments/'
export const crumb = { label: 'Comments', href: home }

/** What stops new readers from making an account, or null. */
export const mail = (ctx: pages.Context): { title: string; text: string } | null => notices.mail(ctx.app, ctx.auth, ctx.req.url.origin)

/** Says that the limits count every visitor as one, or null. */
export const proxy = (ctx: pages.Context): { title: string; text: string; link: boolean } | null => notices.proxy(ctx.app, ctx.auth, (name: string) => ctx.req.header(name))

/** The comment in the address with who wrote it, or a 404. */
export function find(ctx: pages.Context): any {
  try {
    return ctx.pb().collection('comments').getOne(ctx.params.id, { expand: 'post,staff' })
  } catch (e: any) {
    if (e.status === 404) throw ctx.httpError(404)
    throw e
  }
}
