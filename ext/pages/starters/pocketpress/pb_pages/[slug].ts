import { describePage } from './_private/describe'
const { settings, homePage, findPage, addresses } = require(__hooks + '/pocketpress/site')

export default {
  load(ctx) {
    const page = findPage(ctx.app, ctx.params.slug)
    if (page) {
      describePage(ctx, page, homePage(ctx.app)?.id === page.id ? '/' : undefined)
      return { page }
    }
    // This route matches every address at the top of the site. What isn't a page may still be /robots.txt,
    // /sitemap.xml, /llms.txt or a file in pb_public, so the rest of the app gets the request.
    try {
      ctx.req.event.next()
    } catch {
      throw ctx.httpError(404)
    }
    return ctx.res.text('') // the answer is already written; this only ends the page
  },
  // The home page is in the sitemap as /.
  sitemap: ({ app }) => addresses(app, 'pages').filter((page: any) => page.id !== settings(app).home),
} satisfies pages.Handlers
