// Changes which roles a person has.
import { meanwhile, print, refused } from 'api'
import { several, typed } from '../../../_private/roles'
import { called, choices, listOf, parents, person } from '../../../_private/people'

export default {
  load(ctx) {
    const { c, who } = person(ctx)
    ctx.meta('title', called(who))
    return { parents: parents(c.name), c, who, ...choices(ctx), value: who.roles, was: print(who.roles), errors: {}, problem: '' }
  },
  post(ctx) {
    const { c, who, roles, was } = ctx.data, value = several(ctx, 'roles').filter((id) => roles.some((r: any) => r.id === id))
    const again = (more: any) => (ctx.res.status(400), { value, ...more })
    if (typed(ctx, 'was') !== was) return again({ problem: meanwhile })
    try {
      ctx.pb().collection(c.name).update(who.id, { roles: value })
    } catch (e) {
      return again(refused(e))
    }
    return ctx.res.redirect(listOf(c.name), { status: 303, flash: `Saved the roles of ${called(who)}.` })
  },
} satisfies pages.Handlers
