// Old URL: /docs/contracts/access/v1 moved to /docs/contracts/scopes/v1.
module.exports = {
  get: (ctx) => ctx.res.redirect('/docs/contracts/scopes/v1', { status: 301 }),
}
