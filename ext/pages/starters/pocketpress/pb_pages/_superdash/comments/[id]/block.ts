import { crumb, find, home } from '../_private/moderate'
const { block, readers } = require(__hooks + '/pocketpress/comments')
const { demoMode } = require(__hooks + '/pocketpress/demo')

export default {
  load(ctx) {
    ctx.meta('title', 'Block reader')
    const comment = find(ctx)
    if (!comment.reader) throw ctx.httpError(404)
    return { comment, name: readers(ctx.app, [comment.reader])[comment.reader].name, demo: demoMode(), parents: [crumb] }
  },
  post(ctx) {
    const { comment, name, demo } = ctx.data
    if (demo) throw ctx.httpError(403, "The demo doesn't block readers: everyone who tries it shares one login.")
    block(ctx.app, comment.reader, true)
    return ctx.res.redirect(`${home}?show=${comment.state}`, { status: 303, flash: `${name} is blocked.` })
  },
} satisfies pages.Handlers
