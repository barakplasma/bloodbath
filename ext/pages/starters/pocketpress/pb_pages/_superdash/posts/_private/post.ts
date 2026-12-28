// The form of a post: its fields, and what its buttons do.
import { print } from 'api'
import { read, type Input } from 'inputs'
import { bodyText, checkBasics, clicked, excerptOf, isPublic, minute, person, readBody, refusal, scheduled } from './press'

const { imageAddress } = require(__hooks + '/pocketpress/document')

export const crumb = { label: 'Posts', href: '/_/posts/' }
export const href = (id: string, page = ''): string => `/_/posts/${id}${page && '/' + page}`

const field = (key: string, type: Input['type'] = 'text'): Input => ({ key, label: key, type })
const texts = ['title', 'slug', 'excerpt', 'cover', 'cover_alt'].map((key) => field(key))

/** What the form shows of a post. */
export function valuesOf(p: any) {
  const auto = excerptOf(p.body)
  return {
    title: p.title, slug: p.slug, cover: p.cover, cover_alt: p.cover_alt, author: p.author, body: bodyText(p.body), comments_closed: p.comments_closed,
    excerpt: p.excerpt === auto ? '' : p.excerpt, // one made from the text goes on following it
    published_at: p.published_at ? p.published_at.slice(0, 16).replace(' ', 'T') : '',
  }
}

/** What a new post starts with: the writer's own name. */
export function blank(ctx: pages.Context) {
  const me = person(ctx)
  return { title: '', slug: '', cover: '', cover_alt: '', excerpt: '', published_at: '', comments_closed: false, author: me.staff ? me.id : '', body: bodyText(null) }
}

/** What every page with the form needs. */
export function form(ctx: pages.Context, p: any, values: any) {
  const me = person(ctx)
  const people = me.all ? ctx.pb().collection('staff').getFullList({ sort: 'name', fields: 'id,name' }) : []
  return {
    me, p, values, errors: {}, was: p ? print([values, p.status]) : '', auto: p ? excerptOf(p.body) : '',
    people: [{ value: '', label: 'No author' }, ...people.map((s: any) => ({ value: s.id, label: s.name }))],
  }
}

/** What was typed, on top of what the form had. */
export function typed(ctx: pages.Context, values: any) {
  const me = person(ctx)
  return read(ctx, [...texts, field('comments_closed', 'bool'), field('body', 'textarea'), field('author'), ...(me.publishes ? [field('published_at')] : [])], values)
}

const statuses: any = { draft: 'draft', review: 'review', publish: 'published' }
const shown = ['title', 'slug', 'excerpt', 'cover', 'cover_alt', 'body', 'published_at', 'author']

/** Saves what was typed in post p, or in a new one, with the state the clicked button gives it. It returns the saved post,
 * or what's wrong. */
export function save(ctx: pages.Context, p: any, values: any, errors: any): { saved?: any; again?: any } {
  const me = person(ctx), status = statuses[clicked(ctx)] ?? p?.status ?? 'draft'
  checkBasics(values, errors)
  const body = readBody(values.body, errors), more: string[] = []
  if (values.cover && !imageAddress(values.cover)) errors.cover = 'Choose a picture from Media.'
  if (!me.publishes && status === 'published') more.push("You can't publish posts. Send it for review.")
  if (!me.all && values.author !== me.id) more.push('Your posts are under your own name.')
  const at = values.published_at
  if (at && !(/^\d{4}-\d\d-\d\dT\d\d:\d\d/.test(at) && isFinite(Date.parse(at + 'Z')))) errors.published_at = 'This must be a date and a time.'
  if (more.length || Object.keys(errors).length) return { again: { errors, more, problem: Object.keys(errors).length ? "This wasn't saved. Check the fields below." : "This wasn't saved." } }

  const record: any = { title: values.title, slug: values.slug, excerpt: values.excerpt, cover: values.cover, cover_alt: values.cover_alt, comments_closed: values.comments_closed, body, status, author: values.author }
  // the input has no seconds: the saved date stays as it is unless another was typed
  if (at !== (p ? valuesOf(p).published_at : '')) record.published_at = at ? at.slice(0, 16).replace('T', ' ') + ':00.000Z' : ''
  const posts = ctx.pb().collection('posts')
  try {
    return { saved: p ? posts.update(p.id, record) : posts.create(record) }
  } catch (e: any) {
    // it was there a moment ago, so a 404 is the rules refusing this change
    return { again: refusal(e, shown) }
  }
}

/** What to say after saving: p is the post before it, if there was one. */
export function said(saved: any, p: any): string {
  if (saved.status === 'published') return scheduled(saved) ? `Scheduled for ${minute(saved.published_at)}.` : p && isPublic(p) ? 'Updated.' : 'Published.'
  if (p?.status === 'published') return "Back to draft. It's no longer on the site."
  if (saved.status === 'review' && p?.status !== 'review') return 'Sent for review.'
  if (saved.status === 'draft' && p?.status === 'review') return 'Back to draft.'
  return saved.status === 'draft' ? 'Draft saved.' : 'Saved.'
}

/** Where to go after saving: the post's own page, with a link to the preview when that's what was asked for. */
export const after = (ctx: pages.Context, saved: any, p: any) =>
  clicked(ctx) === 'preview' ? ctx.res.redirect(href(saved.id) + '?preview=1', 303) : ctx.res.redirect(href(saved.id), { status: 303, flash: said(saved, p) })
