// Makes a new page. It's also where the form of a page that's gone sends what was typed there.
import { after, blank, crumb, form, save, typed } from './_private/page'

export default {
  load(ctx) {
    ctx.meta('title', 'New page')
    return { ...form(ctx, null, blank(ctx)), parents: [crumb] }
  },
  post(ctx) {
    const { values, errors } = typed(ctx, ctx.data.values)
    const { saved, again } = save(ctx, null, values, errors)
    if (saved) return after(ctx, saved, null)
    ctx.res.status(400)
    return { values, ...again }
  },
} satisfies pages.Handlers
