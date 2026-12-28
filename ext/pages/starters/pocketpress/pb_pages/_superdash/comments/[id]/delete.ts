import { refused } from 'api'
import { crumb, find, home } from '../_private/moderate'

export default {
  load(ctx) {
    ctx.meta('title', 'Delete comment')
    return { comment: find(ctx), parents: [crumb] }
  },
  post(ctx) {
    const { id, state } = ctx.data.comment
    try {
      ctx.pb().collection('comments').delete(id)
    } catch (e) {
      ctx.res.status(400)
      return refused(e)
    }
    return ctx.res.redirect(`${home}?show=${state}`, { status: 303, flash: 'Deleted.' })
  },
} satisfies pages.Handlers
