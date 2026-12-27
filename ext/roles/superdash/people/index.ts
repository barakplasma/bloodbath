// The people who can have roles, one collection at a time.
import { all, collections } from '../_private/roles'
import { listOf, named } from '../_private/people'

export const load = (ctx: pages.Context) => {
  const cols = collections(ctx)
  if (!cols.length) return { cols }
  const asked = ctx.req.query('collection'), c = asked ? cols.find((x) => x.name === asked) : cols[0]
  if (!c) throw ctx.httpError(404)
  const roles = all(ctx), q = (ctx.req.query('q') || '').trim(), role = roles.find((r) => r.id === ctx.req.query('role'))?.id ?? '', page = Number(ctx.req.query('page')) || 1
  const pb = ctx.pb(), byName = named(c)
  const filter = [q && pb.filter(byName ? '(email ~ {:q} || name ~ {:q})' : 'email ~ {:q}', { q }), role && pb.filter('roles.id ?= {:role}', { role })].filter(Boolean).join(' && ')
  const found = pb.collection(c.name).getList(page, 50, { sort: 'email', filter })
  return {
    cols, c, roles, q, role, page, last: found.totalPages, total: found.totalItems, found: found.items, byName,
    // one collection at a time, when there are several
    tabs: cols.length > 1 ? cols.map((x) => ({ label: x.name, href: listOf(x.name) + (role ? '&role=' + role : ''), current: x === c })) : undefined,
  }
}
