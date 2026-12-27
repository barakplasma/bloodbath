/// <reference path="../types.d.ts" />

// The site's screens in PocketBase's own dashboard: pocketpress/classic/main.js draws them. Most of what they do goes
// through the record API. Readers' accounts aren't open to the staff, so their names and blocks have an address here.
import { can } from './pocketpress/can'
import { block, blockedReaders, commentsOn, keptBlocks, readers, removeKeptBlock } from './pocketpress/comments'
import { mail, proxy } from './pocketpress/comments-notices'
import { demoMode } from './pocketpress/demo'

$app.onServe().bindFunc((e) => {
  e.uiExtensions.push({ name: 'pocketpress', fs: $os.dirFS(`${__hooks}/pocketpress/classic`) })
  return e.next()
})

const moderates = (e: core.RequestEvent) => {
  if (!can(e.auth, 'comments')) throw new ForbiddenError("Your account can't moderate comments.")
}

// The readers with these ids, and who is blocked. No email address leaves this.
routerAdd('GET', '/api/pocketpress/readers', (e) => {
  moderates(e)
  const { header, host } = e.request!, ids = String(e.requestInfo().query.ids ?? '').split(',').slice(0, 100)
  const notices = [mail(e.app, e.auth!, host), proxy(e.app, e.auth!, (name) => header.get(name))].filter(Boolean).map((n) => ({ kind: 'warning', title: n!.title, text: n!.text }))
  if (!commentsOn(e.app)) notices.unshift({ kind: 'info', title: 'Comments are off', text: "The site shows none. They're turned on under Pages, Site." })
  return e.json(200, { readers: readers(e.app, ids), blocked: blockedReaders(e.app), kept: keptBlocks(e.app), notices })
}, $apis.requireAuth())

routerAdd('POST', '/api/pocketpress/readers', (e) => {
  moderates(e)
  if (demoMode()) throw new ForbiddenError("The demo doesn't block readers: everyone who tries it shares one login.")
  const { action, id } = e.requestInfo().body
  if (typeof id !== 'string' || !['block', 'unblock', 'forget'].includes(action)) throw new BadRequestError('Send an action (block, unblock or forget) and an id.')
  try {
    if (action === 'forget') removeKeptBlock(e.app, id)
    else block(e.app, id, action === 'block')
  } catch {
    throw new NotFoundError()
  }
  return e.noContent(204)
}, $apis.requireAuth())
