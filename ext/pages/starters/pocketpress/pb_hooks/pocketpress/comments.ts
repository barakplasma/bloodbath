// Comments on posts. ../comments.pb.ts checks what is saved; the site's pages and the dashboard read through here.
import { can } from './can'
import { demoMode } from './demo'
import { take, visitor, type Limit } from './comments-limits'

export const longest = 2000 // characters in a comment
const perPage = 50

/** Whether the site has comments (Pages > Site in the dashboard). */
export const commentsOn = (app: core.App): boolean => app.findRecordById('site', 'pocketpresssite').getBool('comments')

/** Whether a post takes comments. */
export const takesComments = (app: core.App, post: core.Record): boolean => commentsOn(app) && !post.getBool('comments_closed')

// Characters nobody sees, or that turn the text after them around.
const unseen = /[\u0000-\u0009\u000b-\u001f\u007f-\u009f\u00ad\u034f\u061c\u115f\u1160\u17b4\u17b5\u180e\u200b-\u200f\u2028-\u202e\u2060-\u206f\u3164\ufeff\uffa0\ufff9-\ufffb]/g

/** What was written, as it's saved: plain text, with at most one empty line in a row. */
export const cleanText = (text: string): string =>
  text.replace(/\r\n?/g, '\n').replace(/\t/g, ' ').replace(unseen, '').replace(/[^\S\n]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim()

/** A name on one line, without what looks like an email or web address in it. */
export const cleanName = (name: string): string => name.replace(/\s+/g, ' ').replace(unseen, '').trim()

/** What's wrong with a name, or ''. */
export function wrongName(name: string): string {
  if (name.length < 2 || name.length > 40) return 'Use 2 to 40 characters.'
  const plain = name.normalize('NFKC') // wide letters and dots are letters and dots
  if (/[@/\\<>]/.test(plain) || plain.split(' ').some((word) => webAddress.test(word))) return "It can't be an email or web address: everyone sees it."
  if (!/[\p{L}\p{N}\p{P}\p{S}]/u.test(plain.replace(/[\u2800\u{1d159}]/gu, ''))) return 'Use a name people can see.' // those two are blank
  return ''
}

// example.com, but not J.R.Smith
const webAddress = /^[\p{L}\p{N}-]+(\.[\p{L}\p{N}-]+)*\.(\p{Ll}{2,}|\p{Lu}{2,}|xn--[a-z\d-]+)[.,!:]?$/u

/** The signed-in reader or someone on the staff, or null: other accounts have nothing to do with comments. */
export function writer(auth: core.Record | null | undefined): { id: string; name: string; staff: boolean; account: core.Record } | null {
  const kind = auth?.collection().name
  if (!auth || (kind !== 'users' && kind !== 'staff')) return null
  return { id: auth.id, name: auth.getString('name'), staff: kind === 'staff', account: auth }
}

/** Why this account can't comment, or ''. */
export function cannot(auth: core.Record | null | undefined): string {
  const who = writer(auth)
  if (!who) return 'Sign in to comment.'
  if (who.staff) return ''
  if (!who.account.verified()) return 'Confirm your email address first.'
  if (who.account.getBool('blocked')) return "You can't comment here."
  if (wrongName(who.name)) return 'Choose a name first.'
  return ''
}

const publishedPost = "id = {:id} && status = 'published' && slug != '' && published_at != '' && published_at <= @now"

const tooMany: Partial<Record<Limit, string>> = {
  'comment-by-day': "That's as many comments as you can write in a day. Come back tomorrow.",
}

/**
 * Saves a new comment, and fills in who wrote it and its state, whatever was sent for those. The post and the account are
 * read in the transaction that saves it: someone may have closed the post or blocked the reader since the request began.
 */
export function saveComment(e: core.RecordRequestEvent) {
  const app = e.app, record = e.record!
  record.set('body', cleanText(record.getString('body')))
  if (e.hasSuperuserAuth()) return e.next() // who may import some, with anyone's name and state
  try {
    app.runInTransaction((tx) => {
      checkComment(tx, record, asNow(tx, e.auth), e.realIP())
      e.app = tx
      e.next()
    })
  } finally {
    e.app = app
  }
}

/** The account as it is in the database now, or null when it's gone. */
function asNow(tx: core.App, auth: core.Record | null | undefined): core.Record | null {
  if (!writer(auth)) return null
  try {
    return tx.findRecordById(auth!.collection().id, auth!.id)
  } catch {
    return null
  }
}

function checkComment(app: core.App, record: core.Record, auth: core.Record | null, ip: string) {
  const who = writer(auth), refuse = (field: string, message: string) => {
    throw new BadRequestError(message, { [field]: new ValidationError('invalid', message) })
  }
  const why = cannot(auth)
  if (why) throw new ForbiddenError(why)
  const text = record.getString('body'), [post] = app.findRecordsByFilter('posts', publishedPost, '', 1, 0, { id: record.getString('post') })
  if (!post || !takesComments(app, post)) refuse('post', "This post doesn't take comments.")
  if (!text) refuse('body', 'Write something first.')
  if ([...text].length > longest) refuse('body', `Use up to ${longest} characters.`)

  const by = who!.staff ? 'staff' : 'reader'
  record.set('reader', who!.staff ? '' : who!.id)
  record.set('staff', who!.staff ? who!.id : '')
  if (app.countRecords('comments', $dbx.hashExp({ post: post!.id, [by]: who!.id, body: text })) > 0) refuse('body', 'You said that already.')
  if (demoMode() || !can(auth, 'comments')) {
    // Everyone who tries a demo shares its logins, so there only the visitor's address counts, whichever login it is.
    const mine: [Limit, string][] = demoMode() ? [] : [['comment-by', `${by}/${who!.id}`], ['comment-by-day', `${by}/${who!.id}`]]
    const limit = take(app, [...mine, ['comment', visitor(ip)]])
    if (limit) throw new TooManyRequestsError(tooMany[limit] ?? 'You wrote a few comments just now. Wait ten minutes, then send this one.')
  }
  // The first one waits. Once a reader has a comment on the site, the next ones are there at once.
  const known = who!.staff || app.countRecords('comments', $dbx.hashExp({ reader: who!.id, state: 'shown' })) > 0
  record.set('state', known ? 'shown' : 'waiting')
}

/** Who moderates changes the state, and nothing else: a comment stays as it was written. */
export function checkState(e: core.RecordRequestEvent) {
  if (e.hasSuperuserAuth()) return
  const record = e.record!, was = record.original()
  for (const field of ['post', 'reader', 'staff', 'body']) {
    if (record.getString(field) !== was.getString(field)) {
      throw new BadRequestError("This wasn't saved.", { [field]: new ValidationError('invalid', "Only a comment's state can change.") })
    }
  }
}

export type Shown = { id: string; name: string; staff: boolean; mine: boolean; state: string; created: string; body: string }

/** One page of a post's comments, oldest first: those on the site, and the signed-in account's own whatever their state. */
export function commentsOf(app: core.App, post: core.Record, auth: core.Record | null, asked?: string) {
  const me = writer(auth), mine = me ? (me.staff ? 'staff = {:me}' : 'reader = {:me}') : ''
  const where = `post = {:post} && (state = 'shown'${mine && ` || ${mine}`})`, values = { post: post.id, me: me?.id ?? '' }
  const total = app.countRecords('comments', $dbx.hashExp({ post: post.id, state: 'shown' }))
  const own = me ? app.countRecords('comments', $dbx.and($dbx.hashExp({ post: post.id, [me.staff ? 'staff' : 'reader']: me.id }), $dbx.not($dbx.hashExp({ state: 'shown' })))) : 0
  const last = Math.max(1, Math.ceil((total + own) / perPage))
  const page = Math.min(last, asked === 'last' ? last : /^[1-9]\d{0,4}$/.test(asked ?? '') ? Number(asked) : 1)
  const found = app.findRecordsByFilter('comments', where, 'created,id', perPage, (page - 1) * perPage, values) as core.Record[]
  const names = namesOf(app, found)
  const list: Shown[] = found.map((c) => {
    const staff = !c.getString('reader')
    return {
      id: c.id, staff, name: names[c.getString('reader') || c.getString('staff')] || (staff ? 'Staff' : 'Reader'),
      mine: !!me && c.getString(me.staff ? 'staff' : 'reader') === me.id,
      state: c.getString('state'), created: c.getString('created'), body: c.getString('body'),
    }
  })
  return { list, total, page, last }
}

/** The names of who wrote these comments, by id. Nothing else about them leaves this function. */
function namesOf(app: core.App, comments: core.Record[]): Record<string, string> {
  const names: Record<string, string> = {}
  for (const [collection, field] of [['users', 'reader'], ['staff', 'staff']]) {
    const ids = [...new Set(comments.map((c) => c.getString(field)).filter(Boolean))]
    if (ids.length) for (const r of app.findRecordsByIds(collection, ids)) names[r!.id] = r!.getString('name')
  }
  return names
}

// ---- for the dashboard, whose pages check the scope `comments` first ----

/** The name of each of these readers, and whether they're blocked. Moderators see no email address. */
export function readers(app: core.App, ids: string[]): Record<string, { name: string; blocked: boolean }> {
  const out: Record<string, { name: string; blocked: boolean }> = {}
  const wanted = [...new Set(ids.filter(Boolean))]
  if (wanted.length) for (const r of app.findRecordsByIds('users', wanted)) out[r!.id] = { name: r!.getString('name') || 'Reader', blocked: r!.getBool('blocked') }
  return out
}

/** The readers who are blocked. */
export const blockedReaders = (app: core.App): { id: string; name: string }[] =>
  app.findRecordsByFilter('users', 'blocked = true', 'name,id', 200, 0).map((r) => ({ id: r!.id, name: r!.getString('name') || 'Reader' }))

/** The blocks that stay after a blocked reader's account was deleted. All that's known of one is when that was. */
export const keptBlocks = (app: core.App): { id: string; created: string }[] =>
  app.findRecordsByFilter('comment_blocks', "id != ''", '-created', 200, 0).map((r) => ({ id: r!.id, created: r!.getString('created') }))

/** Removes one, so a new account for that address can comment. */
export const removeKeptBlock = (app: core.App, id: string) => app.delete(app.findRecordById('comment_blocks', id))

/** Blocks a reader, which also takes their comments off the site, or lets them comment again. */
export function block(app: core.App, id: string, on: boolean) {
  app.runInTransaction((tx) => {
    const reader = tx.findRecordById('users', id)
    reader.set('blocked', on)
    tx.save(reader)
    if (on) tx.db().update('comments', { state: 'hidden' }, $dbx.hashExp({ reader: id })).execute()
  })
}
