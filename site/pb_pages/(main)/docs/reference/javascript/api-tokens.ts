// Old URL: /docs/reference/javascript/api-tokens moved to /docs/reference/javascript/scopes.
module.exports = {
  get: (ctx) => ctx.res.redirect('/docs/reference/javascript/scopes', { status: 301 }),
}
