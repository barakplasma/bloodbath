// The form for a role, new or saved.
import { print, refused } from 'api'
import { check, scopesFor, several, typed } from './roles'
import { undeclared } from 'superdash'

export function form(ctx: pages.Context, role?: any) {
  const has: string[] = role?.scopes ?? []
  const values = { label: role?.label ?? '', name: role?.name ?? '', description: role?.description ?? '', scopes: has }
  const shown = scopesFor(has)
  const groups = [...new Set(shown.map((s) => s.group))].sort((a, b) => (a ? 0 : 1) - (b ? 0 : 1) || a.localeCompare(b))
    .map((group) => ({ label: group || 'This app', scopes: shown.filter((s) => s.group === group) }))
  return { role, values, groups, was: print(values), undeclared: undeclared(ctx), errors: {} as { [input: string]: string }, problem: '' }
}

/** What was typed. */
export function read(ctx: pages.Context) {
  const known = ctx.data.groups.flatMap((g: any) => g.scopes.map((s: any) => s.name))
  const values = {
    label: typed(ctx, 'label'), name: ctx.data.role ? ctx.data.role.name : typed(ctx, 'name'), description: typed(ctx, 'description'),
    scopes: several(ctx, 'scopes').filter((name) => known.includes(name)),
  }
  return { values, errors: (values.label ? {} : { label: 'Give the role a name.' }) as { [input: string]: string } }
}

/** The page again, with what was typed. */
export function again(ctx: pages.Context, values: any, more: any) {
  ctx.res.status(400)
  return { values, problem: check, errors: {}, ...more }
}
export function no(ctx: pages.Context, values: any, e: any) {
  const { problem, errors } = refused(e)
  return again(ctx, values, { errors, problem: Object.keys(errors).length ? check : problem, more: Object.keys(errors).filter((k) => !(k in values)).map((k) => `${k}: ${errors[k]}`) })
}

/** The name code uses, made from what people read: Shop manager is shop-manager. */
export const slug = (label: string) => label.normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
