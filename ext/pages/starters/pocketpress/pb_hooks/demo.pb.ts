/// <reference path="../types.d.ts" />

// What a public demo adds, only with POCKETPRESS_DEMO=1: the hourly reset, and limits on what a visitor who signs in with
// the shown logins can do. Without it, nothing in this file runs.
import { countSave, countShare, countUpload, demoMode, largestFile, most, resetIfDue, saveClient, saveCode, saveToken, saveWithin } from './pocketpress/demo'
import { readMarkdown } from './pocketpress/headless'

if (demoMode()) {
  cronAdd('pocketpress_demo_reset', '0 * * * *', () => resetIfDue($app))

  // First of all, so a demo that just started or slept past the hour is reset before it answers.
  routerUse(new Middleware((e) => {
    resetIfDue(e.app)
    // Pictures as they were uploaded: a demo makes no smaller copies of what visitors send.
    const url = e.request!.url!
    if (url.path.startsWith('/api/files/')) url.rawQuery = ''
    e.response.header().set('X-Robots-Tag', 'noindex')
    return e.next()
  }, -2000, 'pocketpressDemo'))

  // What anyone but a superuser may send. Everything else that changes something is refused: other collections (the
  // reset doesn't clean them up), passwords, emails, one-time passwords, OAuth2 and API tokens.
  const signIn = /^\/api\/_c\/oauth\/v1\/(authorize|token|device|device\/verify|revoke|register)$/ // `pocketone login`, and MCP clients
  const allowed = [
    /^\/api\/collections\/(posts|pages|media|comments)\/records(\/[a-z0-9]+)?$/,
    /^\/api\/collections\/(staff|users)\/(auth-with-password|auth-refresh)$/,
    /^\/api\/collections\/_superusers\/auth-(with-password|with-otp|refresh)$/,
    /^\/api\/collections\/site\/records\/pocketpresssite$/,
    /^\/api\/pocketpress\/(menu|readers)$/, // readers answers with a refusal of its own
    signIn,
    /^\/mcp$/, // each tool's own request comes through here again
    /^\/blog\/[a-z0-9-]+$/, // a comment, which is saved through /api/ too
    /^\/account\/sign-(in|out)$/,
    /^\/_\//, // the dashboard, which saves through /api/
  ]
  /** The address with the collection's name in it: it can have its id instead. */
  const named = (app: core.App, path: string) =>
    path.replace(/^\/api\/collections\/([^/]+)\//, (all, collection) => {
      try {
        return `/api/collections/${app.findCachedCollectionByNameOrId(collection).name}/`
      } catch {
        return all
      }
    })

  // after PocketBase knows who is asking, and before the dashboard answers
  routerUse(new Middleware((e) => {
    const { method } = e.request!, path = e.request!.url!.path
    if (e.auth?.isSuperuser()) return e.next()
    if (path.startsWith('/_/login/forgot')) return e.redirect(303, '/_/login')
    const reads = ['GET', 'HEAD', 'OPTIONS'].includes(method)
    if (!reads && !allowed.some((a) => a.test(named(e.app, path)))) throw new ForbiddenError("The demo doesn't allow this.")
    // model calls, tokens and the other extensions' operations
    if (e.auth && ((path === '/mcp' && !reads && !ownTool(e)) || (path.startsWith('/api/_c/') && !signIn.test(path)))) {
      throw new ForbiddenError("The demo doesn't allow this.")
    }
    if (method === 'POST' && signIn.test(path)) countSignIn(e, path.split('/').pop()!)
    // a form sent for one says so itself, and keeps what was typed
    if (reads && e.auth && gone(e, path)) return e.redirect(303, path.split('/').slice(0, 3).join('/'))
    return e.next()
  }, -995, 'pocketpressDemoLimits'))

  /** Counts what a sign-in leaves in the database against the visitor's share. */
  const countSignIn = (e: core.RequestEvent, step: string) => {
    const sent = (name: string) => e.request!.postFormValue(name)
    if (step === 'register') countShare(e, 'clients')
    else if (step === 'device' || (step === 'authorize' && sent('step') === 'allow')) countShare(e, 'codes')
    // a device asks again and again until someone allows it, which leaves nothing
    else if (step === 'token' && ['authorization_code', 'refresh_token'].includes(sent('grant_type'))) countShare(e, 'tokens')
  }

  /**
   * Whether a request to /mcp calls no tool, or one that is a request to this API, which comes through here again, or
   * reads the skill. The other extensions' tools are neither. Anything unusual in it is refused, so it can't be read in two ways.
   */
  const ownTool = (e: core.RequestEvent): boolean => {
    const { contentLength, header } = e.request!
    if (contentLength < 0 || contentLength > 4 * 1024 * 1024 || !header.get('Content-Type').startsWith('application/json')) return false
    const { method, params, ...rest } = e.requestInfo().body
    if (typeof method !== 'string' || Object.keys(rest).some((key) => key !== 'jsonrpc' && key !== 'id')) return false
    return method !== 'tools/call' || (Object.keys(params ?? {}).every((key) => ['name', 'arguments', '_meta'].includes(key)) && (params?.name === 'mcp_read_skill' || $mcp.tools().includes(params?.name)))
  }

  /** Whether a dashboard page is about a record the reset removed. It leaves a message for the list the browser goes to. */
  const gone = (e: core.RequestEvent, path: string): boolean => {
    const [, collection, id] = /^\/_\/(posts|pages|media|comments)\/([a-z0-9]{15})(\/|$)/.exec(path) ?? []
    if (!id || e.app.countRecords(collection, $dbx.hashExp({ id })) > 0) return false
    const text = "That isn't here any more. The demo goes back to its own content every hour."
    e.setCookie(new Cookie({ name: 'pp_flash', value: encodeURIComponent(JSON.stringify(text)), path: '/', maxAge: 300, httpOnly: true, sameSite: 2 }))
    return true
  }

  const count = (e: core.RecordRequestEvent) => {
    if (!e.hasSuperuserAuth()) countSave(e, e.record!)
    return e.next()
  }
  // the Markdown first, so a text counts with its size
  const countText = (e: core.RecordRequestEvent) => (readMarkdown(e), count(e))
  onRecordCreateRequest(countText, 'posts', 'pages')
  onRecordUpdateRequest(countText, 'posts', 'pages')
  onRecordCreateRequest(count, 'media', 'comments')
  onRecordUpdateRequest(count, 'media', 'comments', 'site')

  onRecordCreate((e) => saveWithin(e), ...Object.keys(most))
  onRecordCreate((e) => saveCode(e), '_oauth_server_codes')
  onRecordCreate((e) => saveClient(e), '_oauth_server_clients')

  onRecordCreateRequest((e) => {
    if (e.record!.getUnsavedFiles('file').some((f) => f!.size > largestFile)) {
      throw new BadRequestError("This wasn't saved.", { file: new ValidationError('too_large', 'The demo takes files up to 2 MB.') })
    }
    countUpload(e)
    return e.next()
  }, 'media')

  // Every way to get an API token ends here. An MCP client gets one until the next reset, and nothing else does.
  onRecordCreate((e) => saveToken(e), '_api_tokens_tokens')

  onMailerSend(() => {
    throw new BadRequestError("The demo doesn't send mail.")
  })
}
