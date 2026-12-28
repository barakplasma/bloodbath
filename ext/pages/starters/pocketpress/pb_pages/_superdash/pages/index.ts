// The site's pages.
import { pageOf, site, states } from '../posts/_private/press'

export const load = (ctx: pages.Context) => {
  const pb = ctx.pb(), page = pageOf(ctx), q = (ctx.req.query('q') ?? '').trim()
  const status = states.find((s) => s.value === ctx.req.query('status'))?.value ?? ''
  const filter = [q && '(title ~ {:q} || slug ~ {:q})', status && 'status = {:status}'].filter(Boolean).join(' && ')
  const found = pb.collection('pages').getList(page, 30, {
    filter: pb.filter(filter, { q, status }), sort: 'title', fields: 'id,title,slug,status,in_nav,nav_label,updated',
  })
  return { q, status, page, last: found.totalPages, rows: found.items, home: site(ctx).home }
}
