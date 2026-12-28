// Roles and their scopes, as the pages show and change them.
import { count } from 'api'

export const home = '/_/roles'
export const crumbs = [{ label: 'Roles', href: home }]
export const check = "This wasn't saved. Check the fields below."

const roles = '_roles_roles'
export const store = (ctx: pages.Context) => ctx.pb().collection(roles)
const byLabel = (a: any, b: any) => nameOf(a).localeCompare(nameOf(b))

/** What a role or a scope is called. */
export const nameOf = (r: any): string => r.label || r.name

/** Every role, by name. */
export const all = (ctx: pages.Context, options = {}): any[] => store(ctx).getFullList(options).sort(byLabel)

/** The role in the address, or a 404. */
export function role(ctx: pages.Context): any {
  try {
    return store(ctx).getOne(ctx.params.id)
  } catch (e: any) {
    throw e.status === 404 ? ctx.httpError(404) : e
  }
}

export type Scope = { name: string; label: string; description: string; group: string; inUse: boolean }

/** The scopes a role can have, by group and name, and those of has that nothing declares: a role keeps them until someone unticks them. */
export function scopesFor(has: string[]): Scope[] {
  const known: Scope[] = $scopes.list().filter((s) => s.assignable).map((s) => ({ ...s, inUse: true }))
  const gone = has.filter((name) => !known.some((s) => s.name === name)).map((name) => ({ name, label: name, description: '', group: '', inUse: false }))
  return [...known, ...gone]
}

/** The collections whose accounts can have roles: the ones with the relation. */
export function collections(ctx: pages.Context): any[] {
  const auth = accounts(ctx), id = ctx.pb().collections.getOne(roles).id
  return auth.filter((c) => c.fields.some((f: any) => f.name === 'roles' && f.type === 'relation' && f.collectionId === id))
}

/** Every collection of accounts. Superusers can do everything already, so theirs never has roles. */
export const accounts = (ctx: pages.Context): any[] =>
  ctx.pb().collections.getFullList({ sort: 'name' }).filter((c: any) => c.type === 'auth' && c.name !== '_superusers')

/** How many people have a role, by collection, without the ones that have none. */
export const holders = (ctx: pages.Context, cols: any[], id: string): { name: string; n: number }[] =>
  cols.map((c) => ({ name: c.name, n: ctx.pb().collection(c.name).getList(1, 1, { filter: ctx.pb().filter('roles.id ?= {:id}', { id }), fields: 'id' }).totalItems }))
    .filter((c) => c.n)

/** 1 person in staff, 2 people in users */
export const inWords = (held: { name: string; n: number }[]) => held.map((c) => `${count(c.n, 'person', 'people')} in ${c.name}`).join(', ')

/** What was sent for an input that can have several values. */
export function several(ctx: pages.Context, name: string): string[] {
  const request = ctx.req.event.request!
  request.postFormValue(name) // reads the form
  return [...(request.postForm?.[name] ?? [])].map(String)
}
export const typed = (ctx: pages.Context, name: string): string => ctx.req.event.request!.postFormValue(name).trim()

/** A choice with a line about it, for ui.radios. */
export function choice(r: any, note?: any, value = r.id) {
  const ui: superdash.UI = require('ui')
  return { value, label: [ui.html(`<strong>${ui.escape(nameOf(r))}</strong>`), note ? [' ', note] : '', r.description ? [ui.html('<br>'), ui.muted(r.description)] : ''] }
}

/** Whether accounts of a collection may sign in to Superdash: the switch on its Sign-in tab. */
export function signsIn(ctx: pages.Context, collection: string): boolean {
  return ctx.req.event.get('superdash').signsIn(ctx.app.findCollectionByNameOrId(collection))
}
