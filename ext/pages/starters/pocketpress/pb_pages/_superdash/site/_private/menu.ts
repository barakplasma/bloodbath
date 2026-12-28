// The site's menu: the published pages and the blog, in the order visitors see them. pb_hooks/pocketpress/site.ts sorts
// the same way: by number, then by title.
import { site } from '../../posts/_private/press'

export type Item = { id: string; title: string; address: string; label: string; shown: boolean; order: number }

export function items(ctx: pages.Context): Item[] {
  const s = site(ctx)
  const pages = ctx.pb().collection('pages').getFullList({ filter: 'status = "published"', fields: 'id,title,slug,in_nav,nav_label,nav_order' })
  const all: Item[] = pages.map((p: any) => ({
    id: p.id, title: p.title, address: p.id === s.home ? '/' : '/' + p.slug, label: p.nav_label, shown: p.in_nav, order: p.nav_order,
  }))
  all.push({ id: 'blog', title: 'Blog', address: s.home ? '/blog' : '/', label: s.blog_label, shown: s.blog_in_nav, order: s.blog_order })
  return sorted(all)
}

const sortTitle = (i: Item) => (i.id === 'blog' ? i.label : i.title)

/** What's in the menu, in its order, then the rest by title. */
export const sorted = (all: Item[]): Item[] =>
  all.sort((a, b) => Number(b.shown) - Number(a.shown) || (a.shown ? a.order - b.order : 0) || (sortTitle(a) < sortTitle(b) ? -1 : 1))

/** Saves the ones that aren't as they were. */
export function save(ctx: pages.Context, before: Item[], now: Item[]) {
  const pb = ctx.pb()
  for (const i of now) {
    const old = before.find((b) => b.id === i.id)!
    if (old.label === i.label && old.shown === i.shown && old.order === i.order) continue
    if (i.id === 'blog') pb.collection('site').update('pocketpresssite', { blog_label: i.label, blog_in_nav: i.shown, blog_order: i.order })
    else pb.collection('pages').update(i.id, { nav_label: i.label, in_nav: i.shown, nav_order: i.order })
  }
}
