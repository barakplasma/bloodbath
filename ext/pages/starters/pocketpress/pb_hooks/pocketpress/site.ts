// What the public pages read. They run with full rights, so every search a visitor sees the results of goes through
// here, and asks for what's published only.

export type Settings = {
  name: string
  tagline: string
  theme: 'paper' | 'ink' | 'bright'
  /** The id of the page shown at `/`; '' is the blog. */
  home: string
  blog_label: string
  blog_in_nav: boolean
  blog_order: number
  footer: string
}

export type NavLink = { label: string; href: string }

const themes = ['paper', 'ink', 'bright'] as const

/** The site's settings (the one record in `site`). */
export function settings(app: any): Settings {
  const site = app.findRecordById('site', 'pocketpresssite')
  const theme = site.getString('theme')
  return {
    name: site.getString('name'),
    tagline: site.getString('tagline'),
    theme: themes.includes(theme) ? theme : 'paper',
    home: site.getString('home'),
    blog_label: site.getString('blog_label') || 'Blog',
    blog_in_nav: site.getBool('blog_in_nav'),
    blog_order: site.getInt('blog_order'),
    footer: site.getString('footer'),
  }
}

const publishedPage = "status = 'published' && slug != ''"
const publishedPost = "status = 'published' && slug != '' && published_at != '' && published_at <= @now"

const first = (records: any[]) => (records.length ? records[0] : null)

/** The page shown at `/`, or null when that's the blog: none is chosen, or the one chosen isn't published. */
export function homePage(app: any): core.Record | null {
  const { home } = settings(app)
  return home ? first(app.findRecordsByFilter('pages', `id = {:home} && ${publishedPage}`, '', 1, 0, { home })) : null
}

/** The links in the header, in order. */
export function nav(app: any): NavLink[] {
  const site = settings(app)
  const home = homePage(app)?.id
  const links = app.findRecordsByFilter('pages', `in_nav = true && ${publishedPage}`, 'nav_order,title', 50, 0).map((page: any) => ({
    label: page.getString('nav_label') || page.getString('title'),
    href: page.id === home ? '/' : `/${page.getString('slug')}`,
    order: page.getInt('nav_order'),
    title: page.getString('title'),
  }))
  if (site.blog_in_nav) links.push({ label: site.blog_label, href: home ? '/blog' : '/', order: site.blog_order, title: site.blog_label })
  links.sort((a: any, b: any) => a.order - b.order || (a.title < b.title ? -1 : a.title > b.title ? 1 : 0))
  return links.map(({ label, href }: NavLink) => ({ label, href }))
}

/** A published page, by its address. */
export const findPage = (app: any, slug: string): core.Record | null =>
  first(app.findRecordsByFilter('pages', `slug = {:slug} && ${publishedPage}`, '', 1, 0, { slug }))

/** A post that's out, by its address. */
export const findPost = (app: any, slug: string): core.Record | null =>
  first(app.findRecordsByFilter('posts', `slug = {:slug} && ${publishedPost}`, '', 1, 0, { slug }))

/** The newest posts that are out, without the one whose id is given. */
export const latest = (app: any, count: number, without = ''): core.Record[] =>
  app.findRecordsByFilter('posts', `id != {:without} && ${publishedPost}`, '-published_at,-id', count, 0, { without })

/** Every address of a kind, with when it last changed, for the sitemap. */
export const addresses = (app: any, kind: 'posts' | 'pages') =>
  app.findRecordsByFilter(kind, kind === 'posts' ? publishedPost : publishedPage, '-updated', 5000, 0)
    .map((r: any) => ({ id: r.id, params: { slug: r.getString('slug') }, lastmod: r.getString('updated') }))

const perPage = 10

/** One page of the blog, or null when there's no such page. */
export function blogPage(app: any, asked: string | undefined): { posts: core.Record[]; page: number; more: boolean } | null {
  const page = asked === undefined || asked === '' ? 1 : /^[1-9]\d{0,5}$/.test(asked) ? Number(asked) : 0
  if (!page) return null
  // One more than fits says whether there's a next page.
  const found = app.findRecordsByFilter('posts', publishedPost, '-published_at,-id', perPage + 1, (page - 1) * perPage)
  if (!found.length && page > 1) return null
  return { posts: found.slice(0, perPage), page, more: found.length > perPage }
}

/** The public names of the people who wrote these posts, by id. Nothing else about them leaves this function. */
export function authorNames(app: any, posts: any[]): Record<string, string> {
  const ids = [...new Set(posts.map((p) => p.getString('author')).filter(Boolean))]
  const names: Record<string, string> = {}
  if (ids.length) for (const person of app.findRecordsByIds('staff', ids)) names[person.id] = person.getString('name')
  return names
}

/** A record's body, parsed; null when there's none. */
export function bodyOf(record: any): any {
  try {
    return JSON.parse(record.getString('body') || 'null')
  } catch {
    return null
  }
}

/** A date from the database as a Date. */
export const dateOf = (stored: string): Date => new Date(stored.replace(' ', 'T'))

const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']

/** A stored date as "December 26, 2026" (UTC). */
export function longDate(stored: string): string {
  const d = dateOf(stored)
  return isNaN(d.getTime()) ? '' : `${months[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`
}
