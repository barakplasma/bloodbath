// The accounts of the people who read. pb_hooks/pocketpress/comments-accounts.ts does what these pages offer.
export default ((ctx, next) => {
  ctx.res.header('Cache-Control', 'private, no-store')
  ctx.res.header('Referrer-Policy', 'same-origin') // an address here can have a link's token in it
  ctx.meta('noindex', true)
  return next()
}) satisfies pages.Middleware
