// The public pages load scripts, styles and pictures from this site only. To use something from another server (a font,
// statistics, an embedded video), add its address here.
const policy = [
  "default-src 'self'",
  "img-src 'self' data:",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'self'",
].join('; ')

const { fromHere } = require(__hooks + '/pocketpress/comments-accounts')

export default ((ctx, next) => {
  ctx.res.header('Content-Security-Policy', policy)
  if (!fromHere(ctx)) throw ctx.httpError(403, 'This form came from another site.')
  return next()
}) satisfies pages.Middleware
