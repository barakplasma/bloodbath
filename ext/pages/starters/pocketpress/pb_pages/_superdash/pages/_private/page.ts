// The form of a page: its fields, and what its buttons do.
import { print } from 'api'
import { read, type Input } from 'inputs'
import { bodyText, checkBasics, clicked, readBody, refusal, site } from '../../posts/_private/press'

export const crumb = { label: 'Pages', href: '/_/pages/' }
export const href = (id: string, page = ''): string => `/_/pages/${id}${page && '/' + page}`

/** Where a page is on the site. home is the id of the home page. */
export const addressOf = (p: any, home: string): string => (p.id === home && p.status === 'published' ? '/' : '/' + p.slug)

export const menuFields: Input[] = [
  { key: 'show_title', label: 'Show the title', type: 'bool', help: 'Off for a page that starts with a heading of its own.' },
  { key: 'in_nav', label: 'In the menu', type: 'bool' },
  { key: 'nav_label', label: 'Name in the menu', type: 'text', showIf: 'in_nav', help: 'Left empty, it\'s the title.' },
  { key: 'nav_order', label: 'Place in the menu', type: 'number', showIf: 'in_nav', help: 'Lower numbers come first. The Menu tab has the whole menu.' },
]
const texts: Input[] = ['title', 'slug', 'description'].map((key) => ({ key, label: key, type: 'text' }))

export const valuesOf = (p: any) => ({
  title: p.title, slug: p.slug, description: p.description, body: bodyText(p.body),
  show_title: p.show_title, in_nav: p.in_nav, nav_label: p.nav_label, nav_order: p.nav_order,
})

/** What a new page starts with. It goes last in the menu once it's put there. */
export function blank(ctx: pages.Context) {
  const last = ctx.pb().collection('pages').getList(1, 1, { sort: '-nav_order', filter: 'in_nav = true', fields: 'nav_order', skipTotal: true }).items[0]
  return { title: '', slug: '', description: '', body: bodyText(null), show_title: true, in_nav: false, nav_label: '', nav_order: Math.max(last?.nav_order ?? 0, site(ctx).blog_order) + 10 }
}

/** What every page with the form needs. */
export const form = (ctx: pages.Context, p: any, values: any) => ({
  p, values, errors: {}, was: p ? print([values, p.status]) : '', home: site(ctx).home,
})

export const typed = (ctx: pages.Context, values: any) => read(ctx, [...texts, { key: 'body', label: 'body', type: 'textarea' }, ...menuFields], values)

const statuses: any = { draft: 'draft', 'draft-home': 'draft', publish: 'published' }
const shown = ['title', 'slug', 'description', 'body', 'show_title', 'in_nav', 'nav_label', 'nav_order']

/** Saves what was typed in page p, or in a new one. It returns the saved page, or what's wrong. */
export function save(ctx: pages.Context, p: any, values: any, errors: any): { saved?: any; again?: any } {
  const status = statuses[clicked(ctx)] ?? p?.status ?? 'draft'
  checkBasics(values, errors)
  if (values.nav_label.length > 40) errors.nav_label = 'Use at most 40 letters.'
  if (!errors.nav_order && !Number.isInteger(values.nav_order)) errors.nav_order = 'This must be a whole number.'
  const body = readBody(values.body, errors)
  if (Object.keys(errors).length) return { again: { errors, problem: "This wasn't saved. Check the fields below." } }
  const home = !!p && status === 'draft' && site(ctx).home === p.id
  if (home && clicked(ctx) !== 'draft-home') return { again: { errors, asksHome: true } }
  const pages = ctx.pb().collection('pages')
  try {
    const saved = p ? pages.update(p.id, { ...values, body, status }) : pages.create({ ...values, body, status })
    if (home) ctx.pb().collection('site').update('pocketpresssite', { home: '' })
    return { saved }
  } catch (e) {
    return { again: refusal(e, shown) }
  }
}

/** What to say after saving: p is the page before it, if there was one. */
export function said(ctx: pages.Context, saved: any, p: any): string {
  if (saved.status === 'published') return p?.status === 'published' ? 'Updated.' : 'Published.'
  if (p?.status !== 'published') return 'Draft saved.'
  return clicked(ctx) === 'draft-home' ? 'Back to draft. The home page is the blog now.' : "Back to draft. It's no longer on the site."
}

export const after = (ctx: pages.Context, saved: any, p: any) =>
  clicked(ctx) === 'preview' ? ctx.res.redirect(href(saved.id) + '?preview=1', 303) : ctx.res.redirect(href(saved.id), { status: 303, flash: said(ctx, saved, p) })
