// The policy as the pages show and change it. It's kept by the settings API: a switch for each row an extension or
// pocketone.yaml brings (row:<id>), and the app's own rows as text, one per line: who [where filter] => scope, scope@all
import { print, refused } from 'api'

const api = '/api/_c/settings/v1', extension = 'scopes'
export const home = '/_/scopes/'
export const crumbs = [{ label: 'Scopes', href: home }]
export const all = '@all', everyone = '*'

export type Row = { who: string; where: string; grants: string[] }
type Scope = { name: string; title: string; description: string }

/** One line, read as ParseRow (scopes.go) does. */
export function parse(line: string): Row {
  const i = line.indexOf('=>'), head = line.slice(0, i).trim(), at = head.indexOf(' where ')
  return {
    who: (at < 0 ? head : head.slice(0, at)).trim(),
    where: at < 0 ? '' : head.slice(at + 7).trim(),
    grants: line.slice(i + 2).split(',').map((g) => g.trim()).filter(Boolean),
  }
}
export const line = ({ who, where, grants }: Row) => `${who}${where ? ' where ' + where : ''} => ${grants.join(', ')}`

export function policy(ctx: pages.Context) {
  const { fields } = ctx.pb().send(api, {}).sections.find((s: any) => s.extension === extension)
  const values = ctx.pb().send(api + '/get', { query: { extension } }).values
  return {
    values,
    given: fields.filter((f: any) => f.key.startsWith('row:')).map((f: any) => ({ key: f.key, ...parse(f.label), about: f.help, on: values[f.key] as boolean })),
    own: values.rows.split('\n').filter((l: string) => l.trim()) as string[],
    rows: fields.find((f: any) => f.key === 'rows'),
  }
}

/** Saves the policy with some of its values changed: undefined, or what's wrong. */
export function save(ctx: pages.Context, change: { [key: string]: any }): string | undefined {
  const { values } = policy(ctx)
  try {
    ctx.pb().send(api + '/save', { method: 'POST', body: { extension, values: { ...values, ...change } } })
  } catch (e) {
    ctx.res.status(400)
    return refused(e).problem
  }
}

/** One of the app's own rows by its place, from 1, or a 404. was tells whether it's still the one a page was drawn with. */
export function mine(ctx: pages.Context): { n: number; own: string[]; row: Row; was: string } {
  const { own } = policy(ctx), n = Number(ctx.params.n), text = own[n - 1]
  if (text === undefined) throw ctx.httpError(404)
  return { n, own, row: parse(text), was: print(text) }
}

/** What a grant can give, in words. */
export function scopes(ctx: pages.Context): Scope[] {
  const found = $scopes.list(), text = Object.fromEntries(found.map((s) => [s.name, s.description])), label = Object.fromEntries(found.map((s) => [s.name, s.label]))
  return found
    .filter((s) => !s.name.endsWith(all) && (!s.collections.length || s.collections.some((c) => c !== '_superusers'))) // the others are superusers' alone
    .map((s) => ({ name: s.name, title: s.label + (s.name.endsWith(':read') && label[s.name.slice(0, -5)] === s.label ? ' (read only)' : ''), description: s.description }))
    .filter((s) => !(s.name.endsWith(':read') && s.description && text[s.name.slice(0, -5)] === s.description)) // the same as the whole one
    .sort((a, b) => a.title.localeCompare(b.title))
}

/** A grant in words: what it's for, whether it reaches everyone's data, and what that allows. */
export function named(list: Scope[], grant: string) {
  const wide = grant.endsWith(all), name = wide ? grant.slice(0, -all.length) : grant
  const s = list.find((x) => x.name === name)
  return { name, wide, title: name === '*' ? 'Everything' : s?.title ?? name, description: s?.description ?? '' }
}

/** The collections accounts are in. Superusers can do everything already. */
export const collections = (ctx: pages.Context): string[] =>
  ctx.pb().collections.getFullList({ sort: 'name' }).filter((c: any) => c.type === 'auth' && c.name !== '_superusers').map((c: any) => c.name)
