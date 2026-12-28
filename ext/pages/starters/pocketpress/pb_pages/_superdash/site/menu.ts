// The site's menu. Every button saves the whole form, so moving something keeps what was typed.
import { meanwhile, print } from 'api'
import { clicked, refusal, sent } from '../posts/_private/press'
import { items, save, sorted, type Item } from './_private/menu'

export default {
  load(ctx) {
    const list = items(ctx)
    return { list, was: print(list), errors: {}, at: ctx.req.query('at') ?? '' }
  },
  post(ctx) {
    ctx.req.files('') // reads the form
    const before: Item[] = ctx.data.list, errors: any = {}
    const now = before.map((i): Item => {
      if (!sent(ctx, 'has.' + i.id)) return { ...i } // published since the page was opened
      const label = sent(ctx, 'label.' + i.id).trim()
      if (i.id === 'blog' && !label) errors.blog = 'Give the blog a name.'
      if (label.length > 40) errors[i.id] = 'Use at most 40 letters.'
      return { ...i, label, shown: sent(ctx, 'shown.' + i.id) === 'on' }
    })
    const again = (more: any) => (ctx.res.status(400), { list: now, errors, ...more })
    if (Object.keys(errors).length) return again({ problem: "This wasn't saved. Check the names below." })
    if (sent(ctx, 'was') !== ctx.data.was) return again({ problem: meanwhile })

    // the ones that weren't in the menu go last
    for (const i of now) if (i.shown && !before.find((b) => b.id === i.id)!.shown) i.order = Number.MAX_SAFE_INTEGER
    const list = sorted(now), shown = list.filter((i) => i.shown), [way, id] = clicked(ctx).split(':')
    const from = shown.findIndex((i) => i.id === id), to = from + (way === 'up' ? -1 : 1)
    const moves = (way === 'up' || way === 'down') && from >= 0 && !!shown[to]
    if (moves) [shown[from], shown[to]] = [shown[to], shown[from]]
    shown.forEach((i, n) => { i.order = (n + 1) * 10 })
    try {
      save(ctx, before, list)
    } catch (e) {
      return again(refusal(e, []))
    }
    return ctx.res.redirect('/_/site/menu' + (moves ? `?at=${way}:${id}` : ''), { status: 303, flash: moves ? 'Moved.' : 'Saved.' })
  },
} satisfies pages.Handlers
