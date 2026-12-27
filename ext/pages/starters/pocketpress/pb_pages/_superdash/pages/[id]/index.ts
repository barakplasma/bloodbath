// A page of the site, and its form.
import { meanwhile } from 'api'
import { after, blank, crumb, form, save, typed, valuesOf } from '../_private/page'
import { find, gone, sent } from '../../posts/_private/press'

export default {
  load(ctx) {
    const p = find(ctx, 'pages')
    if (!p && ctx.req.method !== 'POST') throw ctx.httpError(404)
    ctx.meta('title', p?.title ?? 'New page')
    return { ...form(ctx, p, p ? valuesOf(p) : blank(ctx)), parents: [crumb] }
  },
  post(ctx) {
    const { p, was } = ctx.data, { values, errors } = typed(ctx, ctx.data.values)
    const again = (more: any, status = 400) => (ctx.res.status(status), { values, errors, ...more })
    // What was typed isn't lost when there's nothing to save it in: this becomes the form of a new page that has it.
    if (!p) return again({ problem: gone('page') }, 409)
    if (sent(ctx, 'was') !== was) return again({ problem: meanwhile })
    const done = save(ctx, p, values, errors)
    if (done.saved) return after(ctx, done.saved, p)
    if (!find(ctx, 'pages')) return again({ p: null, problem: gone('page') }, 409)
    return again(done.again)
  },
} satisfies pages.Handlers
