// The accounts of readers: whether anyone can make one now, and what the pages in pb_pages/account do. They're in the
// collection `users`. The staff have their own, `staff`, and nothing here makes or changes one of those.
import { commentsOn, cleanName, wrongName } from './comments'
import { network, release, take, visitor, type Limit } from './comments-limits'
import { demoMode, within } from './demo'

// ---- mail ----

// Whether a provider of mail.fallback/v1 sends this app's mail isn't something the contract can be asked. So a message to
// nobody goes the way every message goes. ../comments.pb.ts is the last provider, and answers it when no other one did.
const probe = 'X-PocketPress-Probe'
const nobody = 'pocketpress: no provider sends mail'
let known = { ready: false, until: 0 }

/** The last provider of mail.fallback/v1: it passes on every message but the one that asks whether there are others. */
export const lastProvider: contracts.mail.fallback.v1.Sender = {
  send(m) {
    if (m.headers?.[probe]) throw new ContractError('none', nobody)
    throw new ContractError('pass', 'left to PocketBase')
  },
}

/** Whether the app can send mail: through its SMTP server, a provider of mail.fallback/v1, or the inbox of dev mode. */
export function mailReady(app: core.App): boolean {
  if (demoMode()) return false
  if (app.settings().smtp.enabled || app.isDev()) return true
  if (known.until > Date.now()) return known.ready
  let ready = true
  try {
    app.newMailClient().send(new MailerMessage({ to: [], subject: 'Can this app send mail?', text: '-', headers: { [probe]: '1' } }))
  } catch (e) {
    // "sendmail" is what's left when the providers are a list in pocketone.yaml without the one above. The others are a
    // provider that says it's off. One that only misses a recipient would send the rest.
    ready = !new RegExp(`${nobody}|sendmail|exit status|\\b(is off|disabled|not configured)\\b`, 'i').test(String(e))
  }
  known = { ready, until: Date.now() + 60000 }
  return ready
}

const enoughMail = 'This address got as many emails as it may for now.'

/** Counts an email to a reader, and refuses it when they or the app got too many. It covers every email about an account. */
export function countMail(e: core.MailerRecordEvent, kind: 'mail' | 'mail-reset' = 'mail') {
  const to = (e.message!.to[0]?.address ?? '').toLowerCase().replace(/\+.*(?=@)/, '') // ann+blog@ is ann@, for most providers
  const limit = take(e.app, [['mail-to', to], ['mail-to-day', to], [kind, 'all']])
  if (limit) throw new TooManyRequestsError(limit === kind ? 'The app sent as many emails to readers as it may in an hour.' : enoughMail)
  return e.next()
}

/**
 * Counts an email with a link for a new password. Those have an hourly number of their own, so readers get theirs however
 * many people sign up. One that a sign-up sends, to an address with an account, counts as a sign-up's: see signUp.
 */
export const countReset = (e: core.MailerRecordEvent) => countMail(e, e.record!.getBool('pending') ? 'mail' : 'mail-reset')

// ---- who can make an account ----

const names: Record<string, string> = { github: 'GitHub', google: 'Google', gitlab: 'GitLab', oidc: 'your account', oidc2: 'your account', oidc3: 'your account' }

/** The ways to sign in: with a password, and with each provider that is set up in the collection users. */
export function ways(app: core.App): { password: boolean; providers: { name: string; label: string }[] } {
  const users = app.findCachedCollectionByNameOrId('users')
  const providers = demoMode() || !users.oauth2.enabled ? [] : [...users.oauth2.providers]
  return {
    password: users.passwordAuth.enabled,
    providers: providers.map((p) => ({ name: p.name, label: p.displayName || names[p.name] || p.name[0].toUpperCase() + p.name.slice(1) })),
  }
}

/** Whether a new reader can make an account now: by email, with a provider, or at all. */
export function openings(app: core.App): { email: boolean; providers: { name: string; label: string }[]; any: boolean } {
  if (demoMode() || !commentsOn(app)) return { email: false, providers: [], any: false }
  const { password, providers } = ways(app), email = password && mailReady(app)
  return { email, providers, any: email || providers.length > 0 }
}

/** What a request for a new account or a new password counts as: the visitor's, and with IPv6 their network's too. */
const asked = (what: 'sign-up' | 'forgot', ip: string): [Limit, string][] => {
  const net = network(ip)
  return net ? [[what, visitor(ip)], [`${what}-net`, net]] : [[what, visitor(ip)]]
}

/** A first sign-in with a provider: it counts as making an account, and takes only a name from what was sent. */
export function checkProvider(e: core.RecordAuthWithOAuth2RequestEvent) {
  if (demoMode()) throw new ForbiddenError("The demo doesn't allow this.")
  if (!e.isNewRecord) {
    // PocketBase gives an account nobody confirmed a random password now, unless it's the one that is signed in
    if (!e.record!.verified() && e.auth?.id !== e.record!.id) e.record!.set('passwordless', true)
    return
  }
  if (!openings(e.app).any) throw new ForbiddenError("New accounts aren't open.")
  if (take(e.app, asked('sign-up', e.realIP()))) throw new TooManyRequestsError('Too many new accounts from here. Try again in an hour.')
  const name = cleanName(e.oAuth2User!.name).slice(0, 40).trim()
  e.createData = { name: wrongName(name) ? '' : name }
}

// ---- signing in ----

/** Lets a sign-in to `users` through, and counts it when it fails. The site's own form comes through here too. */
export function countSignIn(e: core.RecordAuthWithPasswordRequestEvent) {
  if (e.hasSuperuserAuth()) return e.next()
  const tries = attempts(e.realIP(), e.identity) // the account PocketBase looked up, however the request spelled it
  if (tries.length && take(e.app, tries)) throw new TooManyRequestsError('Too many tries. Wait ten minutes, or set a new password.')
  const answer = e.next()
  release(e.app, tries) // it didn't throw, so it was the right password
  return answer
}

/** What a failed sign-in counts as. A demo shows its reader's password, so there's nothing to guess and nothing to count. */
function attempts(ip: string, identity: string): Parameters<typeof take>[1] {
  if (demoMode()) return []
  const from = visitor(ip)
  return [['sign-in-as', `${from}/${identity.trim().toLowerCase()}`], ['sign-in', from]]
}

/** Signs in a reader, or someone on the staff, who comment under their own name. It returns what's wrong, or ''. */
export function signIn(ctx: pages.Context, email: string, password: string): { problem?: string; status?: number } {
  const wrong = { problem: 'That email address and password don’t match an account.', status: 400 }
  if (!email || !password) return wrong
  for (const collection of ['users', 'staff']) {
    try {
      ctx.session.signInWithPassword(email, password, { collection })
      if (collection === 'staff') release(ctx.app, attempts(ctx.req.ip, email)) // it counted as a reader who failed
      return {}
    } catch (e: any) {
      if (e.status === 429) return { problem: e.message, status: 429 }
      if (!e.status || e.status >= 500) throw e
    }
  }
  return wrong
}

/** The signed-in reader's password again, before something that can't be undone. */
export function rightPassword(ctx: pages.Context, password: string): string {
  const tries = attempts(ctx.req.ip, ctx.auth!.email())
  if (take(ctx.app, tries)) return 'Too many tries. Wait ten minutes.'
  if (!ctx.auth!.validatePassword(password)) return "That isn't your password."
  release(ctx.app, tries)
  return ''
}

// ---- the ways into an account ----

/**
 * Whether the reader has a password. Someone who signed up with GitHub, Google or the like has none until they set one with
 * a link by email: PocketBase saved a random one.
 */
export const hasPassword = (reader: core.Record): boolean => !reader.getBool('passwordless')

/** The providers a reader can sign in with. The last way in can't be removed, so then `removable` is false. */
export function linksOf(app: core.App, reader: core.Record): { id: string; label: string; removable: boolean }[] {
  const { password, providers } = ways(app), links = app.findAllExternalAuthsByRecord(reader).map((l) => l!)
  const label = (name: string) => providers.find((p) => p.name === name)?.label
  const works = links.filter((l) => label(l.provider())).length + (password && hasPassword(reader) ? 1 : 0)
  return links.map((l) => ({
    id: l.id, label: label(l.provider()) ?? `${names[l.provider()] ?? l.provider()} (turned off)`, removable: works > (label(l.provider()) ? 1 : 0),
  }))
}

/** Removes one of them. It returns which, or '' when it's gone or the last way in. */
export function removeLink(app: core.App, id: string, link: string): string {
  let label = ''
  app.runInTransaction((tx) => { // so two requests at once don't remove the last two
    const reader = tx.findRecordById('users', id), found = linksOf(tx, reader).find((l) => l.id === link && l.removable)
    if (!found) return
    tx.delete(tx.findAllExternalAuthsByRecord(reader).find((l) => l!.id === link)!)
    label = found.label
  })
  return label
}

/**
 * Saves a reader. A new password signs every browser out, and here it also ends what the account connected: its
 * API tokens and MCP clients. And an address whose blocked account was deleted (keepBlock) starts blocked again.
 */
export function saveReader(e: core.RecordEvent) {
  const reader = e.record!, key = reader.original().tokenKey() // PocketBase makes a new one with a new password, as it saves
  return within(e, (tx) => {
    if (!reader.verified() || !reader.email()) return // whoever only typed the address changes nothing about the block
    for (const kept of tx.findAllRecords(blocks, $dbx.hashExp({ key: addressKey(tx, reader.email()) }))) {
      reader.set('blocked', true)
      tx.delete(kept!)
    }
  }, (tx) => {
    if (key && reader.tokenKey() !== key) endTokens(tx, reader)
  })
}

function endTokens(tx: core.App, reader: core.Record) {
  const of = $dbx.hashExp({ owner_collection: reader.collection().id, owner: reader.id })
  for (const name of ['_api_tokens_tokens', '_oauth_server_codes']) { // a token takes its refresh token with it
    try {
      tx.findCachedCollectionByNameOrId(name)
    } catch {
      continue // that extension is off
    }
    for (const r of tx.findAllRecords(name, of)) tx.delete(r!)
  }
}

const blocks = 'comment_blocks'

const addressKey = (app: core.App, email: string): string =>
  $security.hs256(`pocketpress-block/${email.toLowerCase()}`, app.findCachedCollectionByNameOrId('users').authToken.secret)

/** Deletes a reader. When they were blocked, a hash of their address stays, so a new account for it is blocked too. */
export function keepBlock(e: core.RecordEvent) {
  const reader = e.record!
  if (!reader.getBool('blocked') || !reader.email()) return e.next()
  return within(e, (tx) => {
    const kept = new Record(tx.findCollectionByNameOrId(blocks))
    kept.set('key', addressKey(tx, reader.email()))
    tx.save(kept)
  })
}

// ---- making an account ----

/**
 * Sends a link to finish an account, or, to an address that has one, a link to set its password. The answer is the same
 * either way. No password is asked for here: whoever opens the email chooses it, so nobody can prepare an account for
 * somebody else's address.
 */
export function signUp(ctx: pages.Context, email: string): { problem?: string; status?: number } {
  const { app } = ctx
  if (!openings(app).email) return { problem: "New accounts aren't open.", status: 403 }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || email.length > 200) return { problem: 'Type your whole email address.', status: 400 }
  if (take(app, asked('sign-up', ctx.req.ip))) return { problem: 'Too many new accounts from here. Try again in an hour.', status: 429 }
  const reader = new Record(app.findCollectionByNameOrId('users'))
  reader.setRandomPassword() // before the look below, so an answer takes as long for an address that has an account
  let there = byEmail(app, email)
  if (!there) {
    reader.setEmail(email)
    reader.set('pending', true)
    try {
      app.save(reader)
    } catch (e) {
      there = byEmail(app, email) // someone else was faster
      if (!there) return { problem: "That address can't be used here.", status: 400 }
    }
  }
  try {
    if (there?.verified()) {
      there.set('pending', true) // only here and never saved: countReset sees who asked
      $mails.sendRecordPasswordReset(app, there)
    }
    else $mails.sendRecordVerification(app, there ?? reader)
  } catch (e) {
    if (String(e).includes(enoughMail)) return {} // the earlier emails have links that work
    app.logger().error('PocketPress: the email for a new account was not sent', 'error', String(e))
    if (!there) app.delete(reader)
    return { problem: "We can't send you an email right now, so there's no account yet. Try again later.", status: 503 }
  }
  return {}
}

/**
 * Sends a link to set a new password, if the address has an account. The page says the same either way. The email is sent
 * after the answer, so an address with an account doesn't take the time of sending one longer.
 */
export function forgot(ctx: pages.Context, email: string): { problem?: string; status?: number } {
  if (!mailReady(ctx.app)) return { problem: "This site can't send email right now, so it can't send you a link.", status: 503 }
  if (take(ctx.app, asked('forgot', ctx.req.ip))) return { problem: 'Too many tries. Wait an hour.', status: 429 }
  const reader = byEmail(ctx.app, email)
  if (reader?.verified()) ctx.session.requestPasswordReset(email)
  else if (reader) ctx.session.requestVerification(email)
  return {}
}

function byEmail(app: core.App, email: string): core.Record | null {
  try {
    return app.findAuthRecordByEmail('users', email)
  } catch {
    return null
  }
}

/** The reader a link in an email is for, or null when it ran out or was used. Only readers: staff have the dashboard's links. */
export function readerOf(app: core.App, token: string, kind: 'verification' | 'passwordReset'): core.Record | null {
  if (!token) return null
  try {
    const r = app.findAuthRecordByToken(token, kind)
    const same = String($security.parseUnverifiedJWT(token).email).toLowerCase() === r.email().toLowerCase()
    return same && r.collection().name === 'users' && !(kind === 'verification' && r.verified()) ? r : null
  } catch {
    return null
  }
}

/** What's wrong with a new password, or ''. */
export const wrongPassword = (password: string): string =>
  password.length < 8 ? 'Use at least 8 characters.' : toBytes(password).length > 70 ? 'Use a shorter one.' : ''

/**
 * Sets what the reader chose, confirms the address, and signs them in. The link in the email is used up by it. Only the
 * password opens the account after it: the links to GitHub, Google and others go, and signing in with one makes it again
 * if the provider has the same address.
 */
export function finish(ctx: pages.Context, reader: core.Record, password: string, name?: string) {
  if (name !== undefined) reader.set('name', name)
  reader.set('pending', false)
  reader.setVerified(true)
  setPassword(reader, password)
  ctx.app.runInTransaction((tx) => {
    tx.save(reader)
    tx.deleteAllExternalAuthsByRecord(reader)
  })
  ctx.session.signIn(reader)
}

/** Gives a reader the password they typed. Saving it ends every session, API token and connection: see saveReader. */
export function setPassword(reader: core.Record, password: string) {
  reader.setPassword(password)
  reader.set('passwordless', false)
}

/** Removes the accounts nobody confirmed in a week. */
export function clearPending(app: core.App) {
  const before = new Date(Date.now() - 7 * 86400000).toISOString().replace('T', ' ')
  for (const r of app.findRecordsByFilter('users', 'pending = true && verified = false && updated < {:before}', '', 1000, 0, { before })) app.delete(r!)
}

// ---- the pages ----

/** Whether a form comes from a page of this site. Browsers say so themselves; what isn't a browser has no session to misuse. */
export function fromHere(ctx: pages.Context): boolean {
  if (['GET', 'HEAD', 'OPTIONS'].includes(ctx.req.method)) return true
  const site = ctx.req.header('Sec-Fetch-Site')
  if (site) return site === 'same-origin' || site === 'none'
  const origin = ctx.req.header('Origin')
  return !origin || origin.replace(/^https?:\/\//, '') === ctx.req.event.request!.host
}

const after = 'pp_after'

/** Remembers the post to go back to, from ?next= on the sign-in and sign-up pages. Only a post of this site. */
export function rememberPost(ctx: pages.Context) {
  const next = ctx.req.query('next') ?? ''
  if (/^\/blog\/[a-z0-9-]{1,120}$/.test(next)) ctx.res.cookie(after, next, { maxAge: 86400 })
}

/** Goes to that post, or to the account's page. */
export function goBack(ctx: pages.Context, flash?: string) {
  const next = ctx.req.cookie(after) ?? '', post = /^\/blog\/[a-z0-9-]{1,120}$/.test(next)
  if (next) ctx.res.clearCookie(after)
  return ctx.res.redirect(post ? `${next}#comments` : '/account', { status: 303, flash })
}

export const sent = (ctx: pages.Context, name: string): string => ctx.req.event.request!.postFormValue(name)
