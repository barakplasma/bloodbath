// Sends the browser to a download: one file or folder (?path=), or the ticked ones of a list.
import { download, param } from './_private/files'

export const get = (ctx: pages.Context) => download(ctx, [param(ctx, 'path')])

export const post = (ctx: pages.Context) => {
  const form = ctx.req.event.request
  form.postFormValue('path') // reads the form
  return download(ctx, [...(form.postForm?.path ?? [])])
}
