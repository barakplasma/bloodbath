// The posts this account may see. An author's own come first, under a tab of their own.
import { now, pageOf, person, states } from './_private/press'

const filters: any = {
  draft: 'status = "draft"', review: 'status = "review"',
  published: 'status = "published" && published_at <= {:now}', scheduled: 'status = "published" && published_at > {:now}',
}

export const load = (ctx: pages.Context) => {
  const me = person(ctx), pb = ctx.pb(), page = pageOf(ctx)
  const q = (ctx.req.query('q') ?? '').trim(), all = ctx.req.query('show') === 'all'
  const status = states.find((s) => s.value === ctx.req.query('status'))?.value ?? '', mine = !me.all && !all
  const filter = [mine && 'author = {:me}', q && '(title ~ {:q} || excerpt ~ {:q} || author.name ~ {:q})', status && filters[status]].filter(Boolean).join(' && ')
  const found = pb.collection('posts').getList(page, 30, {
    filter: pb.filter(filter, { me: me.id, q, now: now() }), sort: '-updated', expand: 'author',
    fields: 'id,title,slug,status,published_at,updated,author,expand.author.name',
  })
  return {
    me, q, status, mine, show: !me.all && all ? 'all' : '', page, last: found.totalPages, rows: found.items,
    // others' posts are only there once they're published
    states: me.all || mine ? states : [],
    ...(me.all ? {} : { tabs: [{ label: 'Yours', href: '/_/posts/', current: mine }, { label: "Everyone's", href: '/_/posts/?show=all', current: !mine }] }),
  }
}
