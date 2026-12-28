// What the Files pages share.

export type Entry = { name: string; kind: 'folder' | 'file' | 'link' | 'other'; size?: number; modified: string; open: boolean; list?: boolean }
export type List = { path: string; open: boolean; entries: Entry[]; total: number; next?: string }
export type Text = { path: string; size: number; modified: string; offset: number; next?: number; text: string }

const api = '/api/_c/files/v1'
export const home = '/_/files/'
/** The address of a folder, or with page 'view' or 'download' of a file. */
export const href = (path: string, page = '', more = '') => home + page + (path ? '?path=' + encodeURIComponent(path) : '') + more
export const join = (folder: string, name: string) => (folder ? folder + '/' + name : name)

/** Asks files/v1. What it refuses becomes this page's error, with its message, except a status the page has its own
 * words for: then there's no answer. */
export function ask<T>(ctx: pages.Context, op: string, options: any, own?: number): T | undefined {
  try {
    return ctx.pb().send(api + op, options)
  } catch (e: any) {
    if (e.status === own) return
    if (e.status >= 400 && e.status < 500) throw ctx.httpError(e.status, e.response?.message)
    throw e
  }
}

export const param = (ctx: pages.Context, name: string): string => String(ctx.req.query(name) ?? '')

/** The folders above a path, from the app's folder down, for the line above a list and a file's heading. */
export const above = (path: string) => {
  const names = path.split('/').filter(Boolean)
  return [{ label: 'Files', href: home }, ...names.map((label, i) => ({ label, href: href(names.slice(0, i + 1).join('/')) }))].slice(0, -1)
}

/** Sends the browser to a download of the paths. The link works once. */
export function download(ctx: pages.Context, paths: string[]) {
  const { url } = ask<{ url: string }>(ctx, '/share', { method: 'POST', body: { paths } })!
  return ctx.res.redirect(url, { status: 303 })
}
