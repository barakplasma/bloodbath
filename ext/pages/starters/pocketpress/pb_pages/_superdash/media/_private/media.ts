import { person } from '../../posts/_private/press'

// Shared by the Media pages. They read and write as the signed-in account, so the media collection's rules decide.
export const home = '/_/media'
export const crumb = { label: 'Media', href: home }

export type Picture = { id: string; src: string; thumb: string; alt: string; mine: boolean }

/** Whether the account may change everyone's pictures. It only decides which buttons are there: the API rule is what holds. */
const changesAll = (ctx: pages.Context): boolean => {
  const me = person(ctx)
  return me.all || me.pages
}

export function picture(ctx: pages.Context, m: any, all = changesAll(ctx)): Picture {
  const src = `/api/files/media/${m.id}/${m.file}`
  return { id: m.id, src, thumb: src + '?thumb=320x240', alt: m.alt, mine: all || m.uploaded_by === ctx.auth!.id }
}

/** The picture in the address, or a 404. */
export function find(ctx: pages.Context): Picture {
  try {
    return picture(ctx, ctx.pb().collection('media').getOne(ctx.params.id))
  } catch (e: any) {
    throw e.status === 404 ? ctx.httpError(404) : e
  }
}

export function list(ctx: pages.Context, size: number) {
  const page = Math.max(1, Math.trunc(Number(ctx.req.query('page'))) || 1)
  const found = ctx.pb().collection('media').getList(page, size, { sort: '-created,-id' })
  const all = changesAll(ctx)
  return { items: found.items.map((m: any) => picture(ctx, m, all)), page, last: Math.max(1, found.totalPages), total: found.totalItems }
}

/** Saves one uploaded file. A superuser isn't on the staff, so theirs have no uploader. */
export function add(ctx: pages.Context, file: any, alt = ''): Picture {
  const uploaded_by = ctx.auth!.collection().name === 'staff' ? ctx.auth!.id : ''
  return picture(ctx, ctx.pb().collection('media').create({ file, alt, uploaded_by }))
}

/** What to say when PocketBase refused a file. */
export function refusal(e: any): string {
  const { problem, errors } = require('api').refused(e) // throws what isn't a refusal
  return errors.file || errors.alt || problem
}
