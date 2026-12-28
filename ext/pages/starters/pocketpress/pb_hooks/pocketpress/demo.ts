import { hasRoles } from './can'

// The public demo: off unless POCKETPRESS_DEMO=1 is in the app's environment. Only then does anything reset.
// ../demo.pb.ts calls resetIfDue and limits what a visitor can do.

/** Whether this is a public demo, whose content goes back to the stock content every hour. */
export const demoMode = (): boolean => process.env.POCKETPRESS_DEMO === '1'

const hour = 3600000

/** When a demo resets next: the start of the next hour. */
export const nextReset = (now = Date.now()): Date => new Date((Math.floor(now / hour) + 1) * hour)

/** The logins a demo shows on its pages, with the role each has. They're made only in a demo. */
export const logins = [
  { role: 'admin', name: 'Ada', email: 'ada@example.com', password: 'pocketpress' },
  { role: 'editor', name: 'Edie', email: 'edie@example.com', password: 'pocketpress' },
  { role: 'author', name: 'Arthur', email: 'arthur@example.com', password: 'pocketpress' },
]

const loginId = (role: string) => `demo${role}`.padEnd(14, '0') + '1' // 15 characters, the same after every reset

// The hour of the last reset is in the database, so a restart doesn't forget it.
const lastReset = 'pocketpress/demo-reset'
let done = -1 // that hour, so a request usually has nothing to look up
let retryAt = 0

/** How many posts, pages, pictures and comments a demo holds, and how large a file can be. */
export const most: Record<string, number> = { posts: 100, pages: 30, media: 60, comments: 200 }
export const largestFile = 2 * 1024 * 1024
/** Uploads between two resets, whatever happens to the pictures afterwards: 400 MB at most. */
const mostUploads = 200
/**
 * What can be saved between two resets. A post saved again takes no more room, but every save is also in the database's
 * history (point-in-time restore), which is kept for days. Each save counts as its text and a little for the rest.
 */
const mostSaved = 64 * 1024 * 1024
const perSave = 20 * 1024
/** Sign-ins with a code, as `pocketone login` does, that can wait at the same time, and those of MCP clients with one login. */
const mostCodes = 20
/** The MCP clients that can sign in with one login between two resets, and those of everyone that can register. */
const mostTokens = 40
const mostClients = 100
/** The longest text, in Markdown, that a post or page is saved from. */
export const longestMarkdown = 50000
/** One visitor's share of these between two resets, so the first one doesn't use it all. */
const shares = { uploads: 50, saved: mostSaved / 4, codes: 10, clients: 10, tokens: 10 }

// The uploads and saves since the last reset, in the database, so every request and a restarted app count on.
const uploadsKey = 'pocketpress/demo-uploads'
const savedKey = 'pocketpress/demo-saved'
// The tokens MCP clients got since the last reset, by login. One that's signed out again still counts.
const tokensKey = 'pocketpress/demo-tokens'
// Files the last reset has yet to delete: 'due', then 'running'. Meanwhile there are no uploads.
const filesKey = 'pocketpress/demo-files'

// What each visitor has used. It's only in memory: the limits for everyone together are what holds.
const used = new Map<string, number>()

/** Counts against the visitor's share. A private address is a proxy in front of the app, so it's no one visitor. */
export function countShare(e: core.RequestEvent, what: keyof typeof shares, size = 1) {
  const ip = e.realIP().replace(/^(0000:){5}ffff:(?=.*\.)/, '') // IPv6 comes written out in full
  if (/^(127|10|192\.168|172\.(1[6-9]|2\d|3[01]))\.|^(0000:){7}0001$|^f[cd]/.test(ip)) return
  // an IPv6 visitor has a whole network of addresses, which counts as one
  const key = `${what} ${ip.split(':').slice(0, 4).join(':')}`, now = (used.get(key) ?? 0) + size
  if (now > shares[what]) throw new TooManyRequestsError("You've used your share of the demo. It starts again at the next full hour.")
  used.set(key, now)
}

/** Counts an upload before its file is written, and refuses one too many. */
export function countUpload(e: core.RequestEvent) {
  const app = e.app
  if (app.countRecords('media') >= most.media) full('media') // which saveWithin makes sure of, but this one costs no upload
  countShare(e, 'uploads')
  app.runInTransaction(() => { // one at a time
    if ($kv.get(filesKey)) throw new TooManyRequestsError('The demo is being reset. Try again in a minute.')
    const n = ($kv.get(uploadsKey) as number | null) ?? 0
    if (n >= mostUploads) throw new TooManyRequestsError('The demo takes no more pictures until the next full hour.')
    $kv.set(uploadsKey, n + 1)
  })
}

/** Counts a save before it's made, and refuses one too many. */
export function countSave(e: core.RequestEvent, record: core.Record) {
  const size = toBytes(JSON.stringify(record.publicExport())).length + perSave
  if (size > 1024 * 1024) throw new BadRequestError('This is too long for the demo.')
  const room = () => {
    const saved = ($kv.get(savedKey) as number | null) ?? 0
    if (saved + size > mostSaved) throw new TooManyRequestsError('The demo takes no more changes until the next full hour.')
    return saved + size
  }
  room() // most refusals end here, without a transaction
  countShare(e, 'saved', size)
  e.app.runInTransaction(() => $kv.set(savedKey, room()))
}

const full = (name: string) => {
  throw new BadRequestError(`The demo keeps up to ${most[name]} ${name}. Delete one first.`)
}

/** Saves a new post, page or picture if there's room. The count and the save are one transaction, so two can't both be the last. */
export function saveWithin(e: core.RecordEvent) {
  const name = e.record!.collection().name
  return within(e, (tx) => {
    if (tx.countRecords(name) >= most[name]) full(name)
  })
}

/**
 * Saves a sign-in code or a refresh token if few of its kind are waiting, and clears the ones that ran out. A login's are
 * for MCP clients, and end at the next reset.
 */
export function saveCode(e: core.RecordEvent) {
  return within(e, (tx) => {
    clearCodes(tx)
    const code = e.record!, kind = code.getString('kind')
    if (kind !== 'device' && code.getString('owner_collection') !== superusers(tx)) {
      if (code.getString('owner_collection') !== staff(tx) || !mcp.test(code.getString('resource'))) {
        throw new ForbiddenError('The demo only connects MCP clients.')
      }
      const end = nextReset().toISOString().replace('T', ' ')
      if (code.getString('expires') > end) code.set('expires', end)
    }
    // a refresh token comes with a token, and saveToken counts those
    const waiting = kind === 'device' ? { kind } : { kind, owner: code.getString('owner') } // a device's gets its owner later
    if (kind !== 'refresh' && tx.countRecords(codes, $dbx.hashExp(waiting)) >= mostCodes) {
      throw new TooManyRequestsError('Too many sign-ins are waiting. Try again in a few minutes.')
    }
  })
}

/** What an MCP client's token is for: this app's /mcp, and nothing else in it. */
const mcp = /^https?:\/\/[^/?#]+\/mcp$/
const superusers = (app: core.App): string => app.findCollectionByNameOrId('_superusers').id
const staff = (app: core.App): string => app.findCollectionByNameOrId('staff').id
const tooMany = () => {
  throw new TooManyRequestsError('Too many MCP clients have signed in to the demo. Try again after the next full hour.')
}

/** Saves an API token: a superuser's as it is, and a login's only for /mcp, until the next reset. */
export function saveToken(e: core.RecordEvent) {
  const token = e.record!
  if (token.getString('owner_collection') === superusers(e.app)) return e.next()
  if (token.getString('owner_collection') !== staff(e.app) || !mcp.test(token.getString('audience'))) {
    throw new ForbiddenError("The demo doesn't give out API tokens.")
  }
  token.set('expires', nextReset().toISOString().replace('T', ' '))
  return within(e, (tx) => {
    const given = ($kv.get(tokensKey) as Record<string, number> | null) ?? {}, owner = token.getString('owner'), n = given[owner] ?? 0
    if (n >= mostTokens) tooMany()
    $kv.set(tokensKey, { ...given, [owner]: n + 1 })
  })
}

/** Where an MCP client that registers itself may be: on the visitor's own computer, or one that people use. */
const clientAddress = /^(http:\/\/(127\.0\.0\.1|localhost|\[::1\])(:\d{1,5})?|https:\/\/(claude\.ai|claude\.com|chatgpt\.com|vscode\.dev|www\.cursor\.com)|(cursor|vscode):\/)\/[^\\\s]*$/

/** Saves an MCP client that registers itself. */
export function saveClient(e: core.RecordEvent) {
  if (!e.record!.getBool('dynamic')) return e.next()
  const addresses: string[] = JSON.parse(e.record!.getString('redirect_uris'))
  if (!addresses.every((address) => clientAddress.test(address))) {
    throw new BadRequestError("The demo doesn't connect clients at this address.")
  }
  return within(e, (tx) => {
    if (tx.countRecords(clients, $dbx.hashExp({ dynamic: true })) >= mostClients) tooMany()
  })
}

/** Signs out every MCP client that isn't a superuser's, and forgets the ones that registered and the sign-ins that wait. */
function clearTokens(tx: core.App) {
  const su = superusers(tx)
  for (const token of tx.findRecordsByFilter(tokens, 'owner_collection != {:su}', '', 0, 0, { su })) tx.delete(token!)
  tx.db().delete(codes, $dbx.exp("kind = 'device' OR (owner_collection != '' AND owner_collection != {:su})", { su })).execute()
  $kv.delete(tokensKey)
  const inUse = [...tx.findAllRecords(tokens), ...tx.findAllRecords(codes)].map((r) => r!.getString('client_id'))
  for (const client of tx.findAllRecords(clients, $dbx.hashExp({ dynamic: true }))) {
    if (!inUse.includes(client!.getString('client_id'))) tx.delete(client!)
  }
}

const tokens = '_api_tokens_tokens'
const clients = '_oauth_server_clients'
const codes = '_oauth_server_codes'
const clearCodes = (app: core.App) => {
  app.db().delete(codes, $dbx.exp('expires <= {:now}', { now: new DateTime().string() })).execute()
}

/** Saves or deletes a record in one transaction with what `check` does before it, and `then` after it. */
export function within(e: core.RecordEvent, check: (tx: core.App) => void, then?: (tx: core.App) => void) {
  const app = e.app
  try {
    app.runInTransaction((tx) => {
      check(tx)
      e.app = tx
      e.next()
      then?.(tx)
    })
  } finally {
    e.app = app
  }
}

/** Resets a demo that hasn't been reset in this clock hour. It does nothing in any other app. */
export function resetIfDue(app: core.App, now = Date.now()) {
  if (!demoMode()) return
  const current = Math.floor(now / hour)
  if (current === done || now < retryAt) return
  try {
    app.runInTransaction((tx) => {
      // a second caller waits for the first one's transaction, and finds the hour here
      if ($kv.get(lastReset) === current) return
      putBack(tx)
      $kv.set(lastReset, current)
    })
    tidyFiles(app)
    done = current
  } catch (e) {
    retryAt = now + 60000
    app.logger().error('PocketPress: the demo was not reset', 'error', String(e))
  }
}

/** Puts a demo's posts, pages, media, site settings and logins back. It refuses to run in any other app. */
export function reset(app: core.App) {
  if (!demoMode()) throw new Error('Only a demo is reset: POCKETPRESS_DEMO is not 1.')
  app.runInTransaction((tx) => putBack(tx))
  tidyFiles(app)
}

/**
 * After a reset, deletes every file in the pictures' storage that isn't a stock picture, also one no record has. Then
 * uploads count from zero again: not before, so what is still on the disk stays counted.
 */
function tidyFiles(app: core.App) {
  let mine = false
  app.runInTransaction(() => {
    mine = $kv.get(filesKey) === 'due'
    if (mine) $kv.set(filesKey, 'running')
  })
  if (!mine) return
  const { media } = require(`${__hooks}/pocketpress/seed`)
  const folder = app.findCollectionByNameOrId('media').baseFilesPath() + '/'
  const keep = media.map((m: { id: string; name: string }) => `${folder}${m.id}/${m.name}`)
  const files = app.newFilesystem()
  try {
    const others = () => files.list(folder).map((f) => f!.key).filter((key) => !keep.includes(key))
    for (const key of others()) {
      try {
        files.delete(key)
      } catch {} // PocketBase deletes a deleted record's files too, at the same time
    }
    const left = others().length
    if (left) throw new Error(`${left} files are still there`)
    $kv.delete(uploadsKey)
    $kv.delete(filesKey)
  } catch (e) {
    $kv.set(filesKey, 'due') // tried again
    throw e
  } finally {
    files.close()
  }
}

function putBack(tx: core.App) {
  const settings = tx.settings()
  if (settings.logs.maxDays) { // every request is a row in the logs, so a demo keeps none
    settings.logs.maxDays = 0
    tx.save(settings)
  }
  const { loadStock, media } = require(`${__hooks}/pocketpress/seed`) // here, since only a demo needs it
  const clear = (collection: string, keep: string[] = []) => {
    for (const r of tx.findAllRecords(collection)) if (!keep.includes(r!.id)) tx.delete(r!)
  }
  clear('posts') // and their comments
  clear('pages')
  clear('media', media.map((m: { id: string }) => m.id)) // these keep their files
  clear('staff', logins.map((l) => loginId(l.role)))
  for (const login of logins) putLogin(tx, login)
  clearCodes(tx)
  clearTokens(tx)
  for (const { name } of $kv.list(`_superdash/prefs/${staff(tx)}/`)) $kv.delete(name) // which dashboard a login opens
  $kv.set(filesKey, 'due')
  $kv.delete(savedKey)
  used.clear()
  loadStock(tx, { editor: loginId('editor'), author: loginId('author') })
  require(`${__hooks}/pocketpress/comments-demo`).putBackComments(tx, { editor: loginId('editor') })
}

function putLogin(tx: core.App, { role, name, email, password }: (typeof logins)[number]) {
  const id = loginId(role)
  let r: core.Record
  try {
    r = tx.findRecordById('staff', id)
  } catch {
    r = new Record(tx.findCollectionByNameOrId('staff'), { id })
  }
  if (r.isNew() || r.getString('name') !== name || r.email() !== email || !r.validatePassword(password)) {
    r.load({ name, email, verified: true })
    // a new password signs everyone out, so only when it's another one
    if (r.isNew() || !r.validatePassword(password)) r.setPassword(password)
    tx.save(r)
  }
  if (hasRoles() && $roles.names(r).join() !== role) $roles.assign(r, [role])
}
