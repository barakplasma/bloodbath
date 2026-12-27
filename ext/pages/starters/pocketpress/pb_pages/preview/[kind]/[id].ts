import { describePage, describePost } from '../../_private/describe'
const { previewAllowed } = require(__hooks + '/pocketpress/preview')

const gone = 'This preview link has expired or is wrong. Open the preview again from the dashboard.'

export default {
  load(ctx) {
    ctx.res.header('Cache-Control', 'no-store').header('Referrer-Policy', 'no-referrer')
    const { kind, id } = ctx.params
    if (!previewAllowed(ctx.app, kind, id, ctx.req.query('until'), ctx.req.query('key'))) throw ctx.httpError(404, gone)
    const [record] = ctx.app.findRecordsByIds(kind, [id])
    if (!record) throw ctx.httpError(404, gone)
    if (kind === 'posts') describePost(ctx, record)
    else describePage(ctx, record)
    ctx.meta('noindex', true)
    return { kind, record }
  },
} satisfies pages.Handlers
