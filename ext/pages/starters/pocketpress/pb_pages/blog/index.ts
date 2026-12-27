const { settings, homePage, blogPage } = require(__hooks + '/pocketpress/site')

export default {
  load(ctx) {
    const site = settings(ctx.app)
    const list = blogPage(ctx.app, ctx.req.query('page'))
    if (!list) throw ctx.httpError(404)
    ctx.meta('title', site.blog_label)
    // When the blog is the home page, that's its address.
    ctx.meta('canonical', (homePage(ctx.app) ? '/blog' : '/') + (list.page > 1 ? `?page=${list.page}` : ''))
    return { site, list }
  },
} satisfies pages.Handlers
