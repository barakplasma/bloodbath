// The editor's uploads: POST /_/media/upload with file and alt -> { id, src, alt }, or { message } when it's refused.
// The dashboard has checked already that it comes from one of its own pages.
import { add, refusal } from './_private/media'

export default {
  get: (ctx) => ctx.res.json(405, { message: 'Send a picture with POST.' }),
  post(ctx) {
    let files: any[]
    try {
      files = [...ctx.req.files('file')]
    } catch {
      return ctx.res.json(400, { message: "The upload didn't arrive whole. It may be too large." })
    }
    if (files.length !== 1) return ctx.res.json(400, { message: 'Send one picture.' })
    try {
      const { id, src, alt } = add(ctx, files[0], ctx.req.event.request!.postFormValue('alt'))
      return ctx.res.json({ id, src, alt })
    } catch (e) {
      return ctx.res.json(400, { message: refusal(e) })
    }
  },
} satisfies pages.Handlers
