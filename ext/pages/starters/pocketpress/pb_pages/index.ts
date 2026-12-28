import { describePage } from './_private/describe'
const { settings, homePage, blogPage } = require(__hooks + '/pocketpress/site')

export default {
  load(ctx) {
    const page = homePage(ctx.app)
    if (page) {
      describePage(ctx, page, '/')
      return { page }
    }
    const list = blogPage(ctx.app, ctx.req.query('page'))
    if (!list) throw ctx.httpError(404)
    if (list.page > 1) ctx.meta('canonical', `/?page=${list.page}`)
    return { list, site: settings(ctx.app) }
  },
} satisfies pages.Handlers
