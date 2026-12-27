// The people who can have roles: accounts of the collections with roles on.
import { all, collections } from './roles'

export const people = '/_/roles/people'
export const listOf = (collection: string) => `${people}?collection=${encodeURIComponent(collection)}`
export const parents = (collection: string) => [{ label: 'People', href: listOf(collection) }]

/** The collection called name, or a 404 when its accounts can't have roles. */
export function collection(ctx: pages.Context, name: string): any {
  const found = collections(ctx).find((c) => c.name === name)
  if (!found) throw ctx.httpError(404)
  return found
}

/** The account in the address, or a 404. */
export function person(ctx: pages.Context) {
  const c = collection(ctx, ctx.params.collection)
  try {
    return { c, who: ctx.pb().collection(c.name).getOne(ctx.params.id) }
  } catch (e: any) {
    throw e.status === 404 ? ctx.httpError(404) : e
  }
}

/** Whether accounts of c have a name to type. */
export const named = (c: any): boolean => c.fields.some((f: any) => f.name === 'name' && f.type === 'text')

export const called = (who: any): string => who.email || who.name || who.username || who.id

/** The roles to choose from. */
export const choices = (ctx: pages.Context) => ({ roles: all(ctx) })
