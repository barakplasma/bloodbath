import { add, home, list, refusal } from './_private/media'

export default {
  load: (ctx) => list(ctx, 48),
  // Without scripts, the form sends the files here. With them, media.js sends each to upload.ts.
  post(ctx) {
    const problems: string[] = []
    let files: any[] = []
    try {
      files = [...ctx.req.files('file')]
    } catch {
      problems.push("The upload didn't arrive whole. It may be too large.")
    }
    if (!files.length && !problems.length) problems.push('Choose a picture first.')
    let done = 0
    for (const file of files) {
      try {
        add(ctx, file)
        done++
      } catch (e) {
        problems.push(`${file.originalName}: ${refusal(e)}`)
      }
    }
    if (!problems.length) return ctx.res.redirect(home, { status: 303, flash: done === 1 ? 'Uploaded.' : `${done} pictures uploaded.` })
    ctx.res.status(400)
    return { ...list(ctx, 48), problems, done }
  },
} satisfies pages.Handlers
