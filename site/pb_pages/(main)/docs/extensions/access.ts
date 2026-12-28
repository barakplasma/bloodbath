// Old URL: /docs/extensions/access moved to /docs/extensions/scopes.
module.exports = {
  get: (ctx) => ctx.res.redirect('/docs/extensions/scopes', { status: 301 }),
}
