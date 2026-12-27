// Changes a role.
import { meanwhile } from 'api'
import { again, form, no, read } from '../_private/form'
import { crumbs, home, nameOf, role, store, typed } from '../_private/roles'

export default {
  load(ctx) {
    const r = role(ctx)
    ctx.meta('title', nameOf(r))
    return { parents: crumbs, ...form(ctx, r) }
  },
  post(ctx) {
    const { values, errors } = read(ctx)
    if (Object.keys(errors).length) return again(ctx, values, { errors })
    if (typed(ctx, 'was') !== ctx.data.was) return again(ctx, values, { problem: meanwhile })
    try {
      store(ctx).update(ctx.data.role.id, { label: values.label, description: values.description, scopes: values.scopes })
    } catch (e) {
      return no(ctx, values, e)
    }
    return ctx.res.redirect(home, { status: 303, flash: `Saved the role ${values.label}.` })
  },
} satisfies pages.Handlers
