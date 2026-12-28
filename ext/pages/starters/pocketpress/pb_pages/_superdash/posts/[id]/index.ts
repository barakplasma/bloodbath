// A post: its form, or what it says for an account that can't change it.
import { meanwhile } from 'api'
import { after, blank, crumb, form, save, typed, valuesOf } from '../_private/post'
import { find, gone, mayEdit, person, sent } from '../_private/press'

export default {
  load(ctx) {
    const p = find(ctx, 'posts'), sending = ctx.req.method === 'POST'
    if (!p && !sending) throw ctx.httpError(404)
    ctx.meta('title', p?.title ?? 'New post')
    if (p && !sending && !mayEdit(person(ctx), p)) {
      const own = person(ctx).all || p.author === ctx.auth!.id // theirs to change, were it a draft
      const by = own || !p.author ? '' : ctx.pb().collection('staff').getOne(p.author, { fields: 'name' }).name
      return { p, own, by, reading: true, parents: [crumb] }
    }
    return { ...form(ctx, p, p ? valuesOf(p) : blank(ctx)), parents: [crumb] }
  },
  post(ctx) {
    const { p, was } = ctx.data, { values, errors } = typed(ctx, ctx.data.values)
    const again = (more: any, status = 400) => (ctx.res.status(status), { values, errors, ...more })
    // What was typed isn't lost when there's nothing to save it in: the page becomes the form of a new post that has it.
    if (!p) return again({ problem: gone('post') }, 409)
    if (!mayEdit(person(ctx), p)) {
      ctx.meta('title', 'New post')
      return again({
        p: null, was: '', values: { ...values, slug: '', author: ctx.auth!.id },
        problem: "This post is published now, so you can't change it any more. What you typed is still below. Save it to keep it as a new post.",
      })
    }
    if (sent(ctx, 'was') !== was) return again({ problem: meanwhile })
    const done = save(ctx, p, values, errors)
    if (done.saved) return after(ctx, done.saved, p)
    // it may have gone between the look above and the save
    if (!find(ctx, 'posts')) return again({ p: null, problem: gone('post') }, 409)
    return again(done.again)
  },
} satisfies pages.Handlers
