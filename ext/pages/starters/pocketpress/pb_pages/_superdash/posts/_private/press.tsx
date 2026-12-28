// What the Posts, Pages, Menu, Site and Media screens share. They all save through ctx.pb(), as the signed-in account, so the
// API rules and pb_hooks/pocketpress.pb.ts decide what may be saved. What's checked here is only for a better message.
import { date, refused } from 'api'
import { badge, muted } from 'ui'

const { plainText, excerptOf } = require(__hooks + '/pocketpress/document')
const { person: personOf } = require(__hooks + '/pocketpress/can')
const { demoMode } = require(__hooks + '/pocketpress/demo')

/** What the signed-in account may do, for the buttons and messages. */
export const person = (ctx: pages.Context) => personOf(ctx.auth!)

/** Whether this account may change the post, as the API rule and the hooks have it. */
export const mayEdit = (me: ReturnType<typeof person>, p: any): boolean =>
  (me.all || (me.writes && p.author === me.id)) && (me.publishes || p.status !== 'published')

/** The site's settings: one record, made by the first migration. */
export const site = (ctx: pages.Context): any => ctx.pb().collection('site').getOne('pocketpresssite')

/** The record in the address, or undefined when it's gone or this account can't see it. */
export function find(ctx: pages.Context, collection: string): any {
  try {
    return ctx.pb().collection(collection).getOne(ctx.params.id)
  } catch (e: any) {
    if (e.status === 404) return undefined
    throw e
  }
}

export const now = (): string => new Date().toISOString().replace('T', ' ')
export const minute = (d: string): string => date(d).slice(0, 16) + ' UTC'
export const pageOf = (ctx: pages.Context): number => Math.max(1, Math.floor(Number(ctx.req.query('page'))) || 1)

// ---- a post's or a page's state ----

export const scheduled = (r: any): boolean => r.status === 'published' && !!r.published_at && r.published_at > now()
export const isPublic = (r: any): boolean => r.status === 'published' && !scheduled(r)

export const states = [
  { value: 'draft', label: 'Draft' },
  { value: 'review', label: 'In review' },
  { value: 'published', label: 'Published' },
  { value: 'scheduled', label: 'Scheduled' },
]
const tones: any = { review: 'warn', published: 'ok', scheduled: 'info' }
export function stateBadge(r: any) {
  const state = scheduled(r) ? 'scheduled' : r.status
  return badge(states.find((s) => s.value === state)?.label ?? state, tones[state])
}

/** The state with the post's date under it. */
export const stateAndDate = (r: any) => <>{stateBadge(r)}{r.status === 'published' && r.published_at ? <><br />{muted(scheduled(r) ? minute(r.published_at) : date(r.published_at).slice(0, 10))}</> : ''}</>

// ---- the body ----

const nothing = '{"type":"doc","content":[{"type":"paragraph"}]}'

/** The body as the editor's textarea holds it. */
export const bodyText = (body: any): string => (body ? JSON.stringify(body) : nothing)

/** The body that was sent. The hooks check what's in it. */
export function readBody(text: string, errors: any): any {
  try {
    return JSON.parse(text || nothing)
  } catch {
    errors.body = "The text didn't arrive as the editor writes it. Try to save again."
  }
}

export { excerptOf }

/** The text of each block, for a page that only shows it. */
export const paragraphs = (body: any): string[] => (body?.content ?? []).map((n: any) => plainText({ type: 'doc', content: [n] })).filter(Boolean)

// ---- saving ----

/** What the API said when it refused, in words for the form. What no input shows goes in the list at the top. */
export function refusal(e: any, shown: string[]) {
  const { problem, errors } = refused(e), more: string[] = []
  if (/unique/i.test(errors.slug ?? '')) errors.slug = 'Something else has this address already.'
  if (/^(failed to|the requested resource)/i.test(problem)) {
    return { errors, more, problem: Object.keys(errors).length ? "This wasn't saved. Check the fields below." : "This wasn't saved: your account can't do that." }
  }
  for (const key of Object.keys(errors)) if (!shown.includes(key)) more.push(errors[key])
  return { errors, more, problem }
}

/** Checks what was typed in the fields posts and pages both have. */
export function checkBasics(values: any, errors: any) {
  if (!values.title) errors.title = 'Give it a title.'
  if (values.slug && !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(values.slug)) errors.slug = 'Use small letters, numbers and dashes, such as my-first-post.'
}

/** Why a record can't be saved any more: someone deleted it, or the demo started again. */
export const gone = (what: string): string =>
  (demoMode() ? `This ${what} is gone: the demo goes back to its own content every hour, or someone deleted it.` : `Someone deleted this ${what} while you had it open.`) +
  ` What you typed is still below. Save it to add it as a new ${what}.`

export const clicked = (ctx: pages.Context): string => ctx.req.event.request!.postFormValue('action')
export const sent = (ctx: pages.Context, name: string): string => ctx.req.event.request!.postFormValue(name)

// ---- parts of the forms ----

/** The body's textarea: kind is 'post' or 'page'. media/editor.js puts the editor in its place. */
export const bodyField = (kind: 'post' | 'page', value: string, error?: string) => (
  <div class="field press-body">
    <label for="body">Text</label>
    <textarea name="body" id="body" data-press-editor={kind} hidden aria-describedby={error ? 'body-error' : undefined}>{value}</textarea>
    <noscript><p class="help">The editor needs JavaScript.</p></noscript>
    {error ? <p class="wrong" id="body-error">{error}</p> : ''}
  </div>
)

/** What's above the form after "Save and preview": the link to the preview. With scripts press.js opens it at once. */
export const previewed = (ctx: pages.Context, href: string) => <>
  <div data-press-said role="alert" hidden></div>
  {ctx.req.query('preview') && ctx.req.method === 'GET' ? <div role="status">Saved. <a href={href} target="_blank" data-preview-link>Open the preview</a></div> : ''}
</>
