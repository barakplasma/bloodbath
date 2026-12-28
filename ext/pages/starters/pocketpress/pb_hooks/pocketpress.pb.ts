/// <reference path="../types.d.ts" />

// What the API rules can't say. These hooks see every request that saves, from the dashboard or straight to the API.
import { can, hasScopes } from './pocketpress/can'
import { excerptOf, imageAddress, problem } from './pocketpress/document'

// Addresses the site has pages of its own for.
const taken = ['account', 'api', 'assets', 'blog', 'feed', 'feed-xml', 'preview', 'sitemap', 'robots', 'llms']

// What an account may do here. Roles have these, and a superuser can change which, in the dashboard's Settings.
if (hasScopes()) {
  $scopes.declare({
    'posts:own': "Write posts, and edit their own until they're published",
    'posts:all': "Write posts, and edit everyone's",
    'posts:publish': 'Publish and unpublish the posts they may edit',
    comments: 'Approve, hide and delete comments, and block readers',
    pages: "Edit pages, the menu and the site's settings",
  }, { group: 'PocketPress' })
}

const refuse = (field: string, message: string) => {
  throw new BadRequestError("This wasn't saved.", { [field]: new ValidationError('invalid', message) })
}

const slugOf = (title: string) =>
  title.normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 100).replace(/-+$/, '')

/** A free address made from the title, when none was typed. */
function fillSlug(e: core.RecordRequestEvent) {
  const record = e.record!
  if (record.getString('slug')) return
  const base = slugOf(record.getString('title')) || record.collection().name.replace(/s$/, '')
  for (let n = 1; n < 100; n++) {
    const slug = n === 1 && !taken.includes(base) ? base : `${base}-${Math.max(n, 2)}`
    if (e.app.countRecords(record.collection().name, $dbx.exp('(slug = {:slug} OR id = {:slug}) AND id != {:id}', { slug, id: record.id })) === 0) {
      record.set('slug', slug)
      return
    }
  }
  refuse('slug', 'Give it an address of its own.')
}

function check(e: core.RecordRequestEvent) {
  fillSlug(e)
  const record = e.record!
  if (taken.includes(record.getString('slug'))) refuse('slug', 'The site uses this address itself.')
  // press_get_content takes either, so one record's address is never another's id
  const { id } = record, name = record.collection().name, slug = record.getString('slug')
  if (e.app.countRecords(name, $dbx.exp('id = {:slug} AND id != {:id}', { id, slug }))) refuse('slug', 'Give it another address.')
  if (record.isNew() && id && e.app.countRecords(name, $dbx.hashExp({ slug: id }))) refuse('id', 'Give it another id.')
  let body: any
  try {
    body = JSON.parse(record.getString('body') || 'null')
  } catch {
    refuse('body', 'It has to be a document from the editor.')
  }
  const wrong = problem(body)
  if (wrong) refuse('body', wrong)
  return body
}

/**
 * Changes or deletes a post that's there. It's read again in the transaction that does it: someone may have published it,
 * given it to another author or deleted it since the request loaded it. refused is for who can't publish.
 */
function asItIsNow(e: core.RecordRequestEvent, refused: () => void) {
  const app = e.app, who = e.auth
  try {
    app.runInTransaction((tx) => {
      let now: core.Record
      try {
        now = tx.findRecordById('posts', e.record!.id)
      } catch {
        throw new NotFoundError()
      }
      if (now.getString('status') === 'published' && !can(who, 'posts:publish')) refused()
      if (!can(who, 'posts:all') && now.getString('author') !== who?.id) throw new NotFoundError()
      e.app = tx
      e.next()
    })
  } finally {
    e.app = app
  }
}

function savePost(e: core.RecordRequestEvent) {
  const record = e.record!, who = e.auth
  // The rules saw the record before the change, so what it may be changed to is checked here.
  if (!can(who, 'posts:all') && record.getString('author') !== who?.id) refuse('author', 'Your posts are under your own name.')
  const published = () => refuse('status', "You can't change a post once it's published.")
  if (!can(who, 'posts:publish')) {
    if (!record.isNew() && record.original().getString('status') === 'published') published()
    if (record.getString('status') === 'published') refuse('status', "You can't publish posts. Send it for review.")
  }
  const cover = record.getString('cover')
  if (cover && !imageAddress(cover)) refuse('cover', 'Pick a picture from Media.')
  const body = check(e)
  if (!record.getString('excerpt')) record.set('excerpt', excerptOf(body))
  if (record.getString('status') === 'published' && !record.getString('published_at')) {
    record.set('published_at', new Date().toISOString().replace('T', ' '))
  }
  return record.isNew() ? e.next() : asItIsNow(e, published)
}

const savePage = (e: core.RecordRequestEvent) => (check(e), e.next())

onRecordCreateRequest(savePost, 'posts')
onRecordUpdateRequest(savePost, 'posts')
onRecordDeleteRequest((e) => asItIsNow(e, () => {
  throw new ForbiddenError("You can't delete a post once it's published.")
}), 'posts')
onRecordCreateRequest(savePage, 'pages')
onRecordUpdateRequest(savePage, 'pages')

// The end of a file's name decides what it's served as, so it comes from what is in the file and not from who uploads it.
onRecordCreate((e) => {
  for (const file of e.record!.getUnsavedFiles('file')) {
    const reader = file!.reader.open()
    try {
      const detected = $filesystem.fileFromBytes(toBytes(reader, 4096), 'picture').name // a name without an end gets the right one, or none
      file!.name = file!.name.replace(/\.[^.]*$/, '') + (/\.[^.]*$/.exec(detected)?.[0] ?? '')
    } finally {
      reader.close()
    }
  }
  return e.next()
}, 'media')

// A picture keeps its file: a new file would get another address, and the posts that show it have the old one.
// The rule saw the picture before the change: who may change only their own can't put one under another name.
onRecordUpdateRequest((e) => {
  const who = e.auth
  if (e.record!.getUnsavedFiles('file').length || e.record!.getString('file') !== e.record!.original().getString('file')) {
    refuse('file', 'Upload it as a new picture.')
  }
  if (!can(who, 'posts:all') && !can(who, 'pages') && e.record!.getString('uploaded_by') !== who?.id) {
    refuse('uploaded_by', 'Your pictures are under your own name.')
  }
  return e.next()
}, 'media')
