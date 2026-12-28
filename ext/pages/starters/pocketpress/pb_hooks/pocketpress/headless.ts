// What a program that runs the site needs besides the record API: text as Markdown, the site and its menu in one answer,
// and a menu saved in one go. ../headless.pb.ts connects it.
import { can, person } from './can'
import { countSave, demoMode, longestMarkdown } from './demo'
import { excerptOf, problem as wrongWith } from './document'
import { fromMarkdown, toMarkdown } from './markdown'
import { previewLink } from './preview'
import { renderBody } from './render'
import { authorNames, bodyOf, findPage, homePage, nav, settings } from './site'

const invalid = (field: string, message: string) => new BadRequestError("This wasn't saved.", { [field]: new ValidationError('invalid', message) })

// ---- saving Markdown ----

const done = 'pocketpress/markdown' // on the request, so the text is read once

/**
 * Turns the "markdown" of a request that saves a post or a page into its body, which the other hooks then check like any
 * other. With "if_updated" the save is refused when the record has changed since then, and with "if_not_published" when it's
 * published.
 */
export function readMarkdown(e: core.RecordRequestEvent) {
  if (e.get(done)) return
  e.set(done, true)
  const sent = e.requestInfo().body, record = e.record!, was = record.isNew() ? null : record.original()
  if (was) unchanged(sent, was)
  if (sent.markdown === undefined) return
  if (sent.body !== undefined) throw invalid('markdown', 'Send the text as markdown or as body, not both.')
  if (typeof sent.markdown !== 'string') throw invalid('markdown', 'This must be text.')
  if (demoMode() && !e.hasSuperuserAuth() && sent.markdown.length > longestMarkdown) throw invalid('markdown', `The demo takes up to ${longestMarkdown} characters.`)
  const old = was && bodyOf(was)
  // the text as it was read changes nothing
  if (old && sent.markdown === markdownOf(was)) return
  const { body, problem } = fromMarkdown(sent.markdown)
  const wrong = problem || wrongWith(body)
  if (wrong) throw invalid('markdown', wrong)
  record.set('body', body)
  // an excerpt made from the text goes on following it
  if (was && record.collection().name === 'posts' && sent.excerpt === undefined && was.getString('excerpt') === excerptOf(old)) record.set('excerpt', '')
}

/** Refuses a change to a record that isn't in the state the request says. */
function unchanged(sent: Record<string, any>, now: core.Record) {
  if (sent.if_updated !== undefined && sent.if_updated !== now.getString('updated')) {
    throw new ApiError(409, 'Someone changed this after you read it. Read it again, and make your change to that.')
  }
  if (sent.if_not_published && now.getString('status') === 'published') throw new ApiError(409, "It's already published.")
}

/**
 * Saves a change, or deletes, with "if_updated" or "if_not_published" in one transaction with a second look, so two can't
 * both be the first.
 */
export function saveUnchanged(e: core.RecordRequestEvent, sent: Record<string, any> = e.requestInfo().body) {
  const app = e.app
  if (sent.if_updated === undefined && !sent.if_not_published) return e.next()
  try {
    app.runInTransaction((tx) => {
      let now: core.Record
      try {
        now = tx.findRecordById(e.record!.collection().name, e.record!.id)
      } catch {
        throw new NotFoundError() // deleted meanwhile
      }
      unchanged(sent, now)
      e.app = tx
      e.next()
    })
  } finally {
    e.app = app
  }
}

// ---- reading ----

/** How many records of a list can have their text as Markdown or HTML, and how long those are together: each is made for the answer. */
export const mostTexts = 20
const mostText = 600000
const mostHtml = 3000000

/** The Markdown of the last long bodies that were asked for, by body: one takes a while to make. */
const made = new Map<string, string>()
function markdownOf(record: core.Record): string {
  const body = record.getString('body')
  let text = made.get(body)
  if (text === undefined) text = toMarkdown(bodyOf(record))
  if (body.length < 10000) return text
  made.delete(body) // the ones used last stay
  made.set(body, text)
  if (made.size > 8) made.delete(made.keys().next().value!)
  return text
}

/**
 * Adds what ?with= asks for to the records of an answer: markdown, html, author (as author_name), and preview, an address
 * for an hour that only those who may edit the record get.
 */
export function addViews(e: core.RecordsListRequestEvent | core.RecordRequestEvent, records: core.Record[]) {
  const wanted = (e.requestInfo().query.with ?? '').split(',').map((w: string) => w.trim())
  const markdown = wanted.includes('markdown'), html = wanted.includes('html')
  const author = wanted.includes('author') && records[0]?.collection().name === 'posts'
  const preview = wanted.includes('preview') && !!e.auth
  if (!records.length || !(markdown || html || author || preview)) return
  if ((markdown || html) && records.length > mostTexts) throw new BadRequestError(`Ask for at most ${mostTexts} at a time (perPage) with their markdown or html.`)
  const fewer = () => new BadRequestError('This is too much for one answer. Ask for fewer at a time (perPage) with their markdown or html.')
  if ((markdown || html) && records.length > 1 && records.reduce((sum, r) => sum + r.getString('body').length, 0) > mostText) throw fewer()
  const names = author ? authorNames(e.app, records) : {}
  const options = { app: e.app, demo: demoMode(), cards: new Map<string, string>() }
  // An expanded back-relation leaves its ids on the record, also those the account can't see: only what's asked for is added.
  const back = backRelations(records[0], e.requestInfo().query.expand ?? '')
  let size = 0
  for (const record of records) {
    record.withCustomData(true)
    if (back.length) record.hide(...back)
    if (markdown) record.set('markdown', markdownOf(record))
    if (html) {
      const text = renderBody(bodyOf(record), options)
      if ((size += text.length) > mostHtml && records.length > 1) throw fewer()
      record.set('html', text)
    }
    if (preview && mayEdit(e.auth, record)) record.set('preview', previewLink(e.app, record.collection().name as 'posts' | 'pages', record.id))
    if (author) record.set('author_name', names[record.getString('author')] ?? '')
  }
}

/** What ?expand= names that isn't a field of the record, such as "comments_via_post". */
const backRelations = (record: core.Record, expand: string): string[] =>
  expand.split(',').flatMap((path) => [path.split('.')[0], path.trim().split('.')[0]]).filter((name) => /\w_via_|\(/.test(name) && !record.collection().fields.getByName(name))

/** Whether an account may edit a post or page, as the API rules have it. */
const mayEdit = (who: core.Record | undefined, record: core.Record): boolean =>
  record.collection().name === 'pages' ? can(who, 'pages') : can(who, 'posts:all') || (can(who, 'posts:own') && record.getString('author') === who?.id)

// ---- deleting ----

/**
 * Refuses to delete a post or page whose title isn't the one in ?if_title= or that has changed since ?if_updated=, or with
 * ?if_unused=1 a picture in use.
 */
export function checkDelete(e: core.RecordRequestEvent) {
  const { if_title, if_unused, if_updated } = e.requestInfo().query, record = e.record!
  if (if_title !== undefined && if_title !== record.getString('title')) throw new ApiError(409, "This one has another title. Nothing was deleted.")
  unchanged({ if_updated }, record)
  if (if_unused === undefined || !record.getString('file')) return
  // the file's name is in no other picture's address
  const file = record.getString('file'), uses = (where: string) => $dbx.exp(where, { file })
  if (e.app.countRecords('posts', uses('instr(cover, {:file}) OR instr(body, {:file})')) || e.app.countRecords('pages', uses('instr(body, {:file})'))) {
    throw new ApiError(409, "A post or page uses this picture, so it wasn't deleted.")
  }
}

/** Where a published post or page is on the site. */
export const addressOf = (app: core.App, type: string, record: { id: string; slug: string }): string =>
  type === 'post' ? `/blog/${record.slug}` : homePage(app)?.id === record.id ? '/' : `/${record.slug}`

/** The header's links, with the page each is for. */
const menu = (app: core.App) =>
  nav(app).map(({ label, href }) => {
    const home = homePage(app)
    const page = href === '/' ? home?.id ?? 'blog' : href === '/blog' ? 'blog' : findPage(app, href.slice(1))!.id
    return { page, label, address: href }
  })

/** The site's settings and menu, which its pages show anyway, and what the account that asks may do. */
export function siteInfo(e: core.RequestEvent) {
  const site = settings(e.app), who = e.auth, may = who && person(who)
  return {
    name: site.name, tagline: site.tagline, footer: site.footer, theme: site.theme, home: homePage(e.app)?.id ?? 'blog', menu: menu(e.app),
    ...(demoMode() && { demo: 'This is a public demo. Everything goes back to its own content at the start of every hour.' }),
    ...(who && may && {
      you: {
        id: who.id, name: who.isSuperuser() ? who.email() : who.getString('name'), account: who.isSuperuser() ? 'superuser' : who.collection().name,
        may: {
          write_posts: may.writes, edit_everyones_posts: may.all, publish_posts: may.publishes, edit_pages_menu_and_settings: may.pages,
        },
      },
    }),
  }
}

// ---- the menu ----

/** Saves the whole menu: the pages in it, in order. A published page that isn't in the list leaves the menu. */
export function saveMenu(e: core.RequestEvent) {
  if (!can(e.auth, 'pages')) throw new ForbiddenError("Your account can't change the menu.")
  const items = e.requestInfo().body.items
  const wrong = (message: string) => new BadRequestError(`The menu wasn't saved. ${message}`)
  if (!Array.isArray(items) || items.length > 50) throw wrong('Send items, a list of up to 50 links.')
  const pages = e.app.findRecordsByFilter('pages', "status = 'published' && slug != ''", '', 0, 0) as core.Record[]
  const site = e.app.findRecordById('site', 'pocketpresssite'), changed = new Set<core.Record>(), seen = new Set<string>()
  const put = (record: core.Record, values: Record<string, any>) => {
    for (const [key, value] of Object.entries(values)) {
      if (record.get(key) === value) continue
      record.set(key, value)
      changed.add(record)
    }
  }
  items.forEach((item: any, i: number) => {
    const id = item?.page, label = item?.label, order = (i + 1) * 10
    if (typeof id !== 'string' || (label !== undefined && typeof label !== 'string')) throw wrong('Each link is { page, label }.')
    if (seen.has(id)) throw wrong(`"${id}" is in it twice.`)
    if (label !== undefined && label.trim().length > 40) throw wrong('A label has at most 40 letters.')
    seen.add(id)
    if (id === 'blog') {
      if (label !== undefined && !label.trim()) throw wrong('The blog needs a label.')
      return put(site, { blog_in_nav: true, blog_order: order, ...(label !== undefined && { blog_label: label.trim() }) })
    }
    const page = pages.find((p) => p.id === id)
    if (!page) throw wrong(`"${id}" isn't a published page. A page is in the menu once it's published.`)
    put(page, { in_nav: true, nav_order: order, ...(label !== undefined && { nav_label: label.trim() }) })
  })
  if (!seen.has('blog')) put(site, { blog_in_nav: false })
  for (const page of pages) if (!seen.has(page.id)) put(page, { in_nav: false })
  if (demoMode() && !e.hasSuperuserAuth()) for (const record of changed) countSave(e, record)
  e.app.runInTransaction((tx) => {
    for (const record of changed) tx.save(record)
  })
  return { menu: menu(e.app) }
}
