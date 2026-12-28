import { refused } from 'api'
import { pageOf, sent } from '../posts/_private/press'
import { home, mail, proxy } from './_private/moderate'
const { block, blockedReaders, commentsOn, keptBlocks, readers, removeKeptBlock } = require(__hooks + '/pocketpress/comments')

const states = [{ value: 'waiting', label: 'Waiting' }, { value: 'shown', label: 'Shown' }, { value: 'hidden', label: 'Hidden' }]

export default {
  load(ctx) {
    const show = ctx.req.query('show') ?? '', state = states.find((s) => s.value === show)?.value ?? 'waiting', blocked = show === 'blocked'
    const comments = ctx.pb().collection('comments'), page = pageOf(ctx)
    const waiting = comments.getList(1, 1, { filter: 'state = "waiting"', fields: 'id' }).totalItems
    const found = blocked ? { items: [], totalPages: 1 } : comments.getList(page, 30, { filter: `state = "${state}"`, sort: state === 'waiting' ? 'created,id' : '-created,-id', expand: 'post,staff' })
    const names = readers(ctx.app, found.items.map((c: any) => c.reader))
    return {
      state, blocked: blocked ? blockedReaders(ctx.app) : null, kept: blocked ? keptBlocks(ctx.app) : [], page, last: found.totalPages, off: !commentsOn(ctx.app), mail: mail(ctx), proxy: proxy(ctx),
      rows: found.items.map((c: any) => ({ ...c, by: c.reader ? names[c.reader] : { name: c.expand?.staff?.name || 'Staff', staff: true } })),
      tabs: [
        ...states.map((s) => ({ label: s.value === 'waiting' && waiting ? `Waiting (${waiting})` : s.label, href: `${home}?show=${s.value}`, current: !blocked && s.value === state })),
        { label: 'Blocked readers', href: `${home}?show=blocked`, current: blocked },
      ],
    }
  },
  post(ctx) {
    const [action, id] = sent(ctx, 'action').split(':'), to = ctx.data.blocked ? 'blocked' : ctx.data.state
    const done = (flash: string) => ctx.res.redirect(`${home}?show=${to}`, { status: 303, flash })
    if (action === 'unblock') {
      if (ctx.data.blocked?.some((r: any) => r.id === id)) block(ctx.app, id, false)
      return done('They can comment again. Their comments stay hidden until you show them.')
    }
    if (action === 'forget') {
      if (ctx.data.kept.some((k: any) => k.id === id)) removeKeptBlock(ctx.app, id)
      return done('A new account for that address can comment.')
    }
    if (action !== 'shown' && action !== 'hidden') throw ctx.httpError(400)
    try {
      ctx.pb().collection('comments').update(id, { state: action })
    } catch (e: any) {
      if (e.status === 404) return done('That comment is gone.')
      ctx.res.status(400)
      return refused(e)
    }
    return done(action === 'shown' ? "It's on the site." : "It's off the site.")
  },
} satisfies pages.Handlers
