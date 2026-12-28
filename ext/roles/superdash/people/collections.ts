// Which collections' accounts can have roles, and turning that on for another.
import { refused } from 'api'
import { accounts, collections, typed } from '../_private/roles'
import { listOf, people } from '../_private/people'

export default {
  load(ctx) {
    const on = collections(ctx).map((c) => c.name)
    ctx.meta('title', 'Collections with roles')
    return {
      parents: [{ label: 'People', href: people }], problem: '',
      locked: ctx.app.settings().meta.hideControls as boolean, // Settings > General: collections aren't changed from the dashboard
      cols: accounts(ctx).map((c) => ({ name: c.name, on: on.includes(c.name), taken: !on.includes(c.name) && c.fields.some((f: any) => f.name === 'roles') })),
    }
  },
  post(ctx) {
    const name = typed(ctx, 'collection'), { cols, locked } = ctx.data
    if (locked || !cols.some((c: any) => c.name === name && !c.on && !c.taken)) throw ctx.httpError(404)
    try {
      $roles.define({ collections: [name] })
    } catch (e: any) {
      ctx.res.status(400)
      return { problem: e.status ? refused(e).problem : String(e.message ?? e) }
    }
    return ctx.res.redirect(listOf(name), { status: 303, flash: `Accounts in ${name} can have roles now.` })
  },
} satisfies pages.Handlers
