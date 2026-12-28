/// <reference path="../types.d.ts" />

// Comments and the accounts of readers: what the API rules can't say. pb_hooks/pocketpress/comments*.ts has the code.
import { checkState, saveComment } from './pocketpress/comments'
import { checkProvider, clearPending, countMail, countReset, countSignIn, keepBlock, lastProvider, saveReader } from './pocketpress/comments-accounts'
import { clearLimits } from './pocketpress/comments-limits'

onRecordCreateRequest((e) => saveComment(e), 'comments')
onRecordUpdateRequest((e) => (checkState(e), e.next()), 'comments')

onRecordCreate((e) => saveReader(e), 'users')
onRecordUpdate((e) => saveReader(e), 'users')
onRecordDelete((e) => keepBlock(e), 'users')
onRecordAuthWithPasswordRequest((e) => countSignIn(e), 'users')
onRecordCreateRequest((e) => {
  if (e.requestInfo().context === 'oauth2') e.record!.set('passwordless', true) // it gets a random one
  return e.next()
}, 'users')
onRecordUpdateRequest((e) => {
  if (e.requestInfo().body.password) e.record!.set('passwordless', false) // a superuser gave them one
  return e.next()
}, 'users')

// The site's own pages send the emails and count them, so the API doesn't. Superusers send them from the dashboard.
const path = /^\/api\/collections\/([^/]+)\/(request-verification|request-password-reset|request-email-change|request-otp)$/
routerUse(new Middleware((e) => {
  const [, collection, action] = path.exec(e.request!.url!.path) ?? []
  if (!action || e.request!.method !== 'POST' || e.auth?.isSuperuser()) return e.next()
  let name = ''
  try {
    name = e.app.findCachedCollectionByNameOrId(collection).name // it can have its id in the address
  } catch {}
  if (name !== 'users') return e.next()
  throw new ForbiddenError("Use the site's own pages for this.")
}, -990, 'pocketpressReaders'))

onRecordAuthWithOAuth2Request((e) => (checkProvider(e), e.next()), 'users')

onMailerRecordVerificationSend((e) => countMail(e), 'users')
onMailerRecordPasswordResetSend(countReset, 'users')
onMailerRecordEmailChangeSend((e) => countMail(e), 'users')
onMailerRecordOTPSend((e) => countMail(e), 'users')
onMailerRecordAuthAlertSend((e) => countMail(e), 'users')

onContracts((e) => {
  e.provide('mail.fallback/v1', lastProvider)
  e.next()
})

cronAdd('pocketpress_comments', '17 * * * *', () => {
  clearLimits($app)
  clearPending($app)
})
