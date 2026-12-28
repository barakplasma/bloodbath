// Asks before deleting a role, then does.
import { refused } from 'api'
import { collections, crumbs, holders, home, nameOf, role, store } from '../_private/roles'

export default {
  load(ctx) {
    const r = role(ctx)
    ctx.meta('title', 'Delete role')
    return { parents: [...crumbs, { label: nameOf(r), href: `${home}/${r.id}` }], role: r, held: holders(ctx, collections(ctx), r.id), problem: '' }
  },
  post(ctx) {
    const { role } = ctx.data
    try {
      store(ctx).delete(role.id)
    } catch (e) {
      ctx.res.status(400)
      return { problem: refused(e).problem }
    }
    return ctx.res.redirect(home, { status: 303, flash: `Deleted the role ${nameOf(role)}.` })
  },
} satisfies pages.Handlers
