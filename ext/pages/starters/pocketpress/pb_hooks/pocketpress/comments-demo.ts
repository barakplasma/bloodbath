// The demo's reader and comments. The hourly reset (./demo.ts) puts them back.

/** The login a demo shows for commenting. It's a reader's, so it doesn't open the dashboard. */
export const readerLogin = { name: 'Rita', email: 'reader@example.com', password: 'pocketpress' }

export const readerId = 'demoreader00001'
const people = [
  { id: readerId, ...readerLogin },
  { id: 'demoreader00002', name: 'Sam', email: 'sam@example.com', password: '' }, // nobody signs in as Sam
]

const comments = [
  { post: 'stockpost000001', reader: readerId, body: 'Can I change the theme later, or do I have to choose between Paper and Ink now?', state: 'shown', created: '2026-12-26 16:20:00.000Z' },
  { post: 'stockpost000001', reader: 'demoreader00002', body: 'Does the feed have the whole post in it, or only the start?\n\nI read everything in a feed reader.', state: 'waiting', created: '2026-12-26 16:45:00.000Z' },
  { post: 'stockpost000001', staff: 'editor', body: 'You can change it any time, Rita: Pages, then Site.', state: 'shown', created: '2026-12-26 16:50:00.000Z' },
  { post: 'stockpost000002', reader: readerId, body: 'The wide pictures look good on a phone too.', state: 'shown', created: '2026-12-24 18:05:00.000Z' },
]

/** Puts the readers and comments of a demo back. The posts are the stock ones already, and their comments went with them. */
export function putBackComments(tx: core.App, staff: { editor: string }) {
  for (const r of tx.findAllRecords('users')) if (!people.some((p) => p.id === r!.id)) tx.delete(r!)
  for (const r of tx.findAllRecords('comment_blocks')) tx.delete(r!) // after the readers: deleting a blocked one makes one
  for (const { id, name, email, password } of people) {
    let r: core.Record
    try {
      r = tx.findRecordById('users', id)
    } catch {
      r = new Record(tx.findCollectionByNameOrId('users'), { id })
      r.setRandomPassword()
    }
    r.load({ name, email, verified: true, blocked: false, pending: false, passwordless: false })
    if (password && !r.validatePassword(password)) r.setPassword(password) // a new one signs everyone out
    tx.save(r)
  }
  const collection = tx.findCollectionByNameOrId('comments')
  for (const [i, { post, reader, staff: by, body, state, created }] of comments.entries()) {
    const r = new Record(collection, { id: `stockcomment${String(i + 1).padStart(3, '0')}` })
    r.load({ post, reader: reader ?? '', staff: by ? staff.editor : '', body, state })
    r.setRaw('created', created)
    tx.save(r)
  }
}
