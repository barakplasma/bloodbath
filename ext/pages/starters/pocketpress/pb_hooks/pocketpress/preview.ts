// Links that show a draft to whoever has them, for an hour. The key signs the kind, the record and the time, so it opens
// that one record and nothing else.

type Kind = 'posts' | 'pages'

const hour = 3600
const now = () => Math.floor(Date.now() / 1000)

// The secret is the one that signs staff sign-ins, so signing everyone out (a new secret) ends every preview link too.
const keyFor = (app: any, kind: string, id: string, until: number): string =>
  $security.hs256(`pocketpress-preview/${kind}/${id}/${until}`, app.findCollectionByNameOrId('staff').authToken.secret)

/** The address of a record's preview, good for an hour. Give it only to someone who may see the record. */
export function previewLink(app: any, kind: Kind, id: string): string {
  const until = now() + hour
  return `/preview/${kind}/${id}?until=${until}&key=${keyFor(app, kind, id, until)}`
}

/** Whether a preview address may be opened. */
export function previewAllowed(app: any, kind: any, id: any, until: any, key: any): boolean {
  if ((kind !== 'posts' && kind !== 'pages') || !/^[a-z0-9]{15}$/.test(String(id))) return false
  if (!/^\d{1,12}$/.test(String(until)) || !/^[a-f0-9]{64}$/.test(String(key))) return false
  const end = Number(until)
  if (end <= now() || end > now() + hour + 60) return false
  return $security.equal(String(key), keyFor(app, kind, id, end))
}
