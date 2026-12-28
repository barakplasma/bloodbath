import { refused } from 'api'
import { crumb, find, home } from '../_private/media'

export default {
  load(ctx) {
    const picture = find(ctx)
    ctx.meta('title', 'Picture')
    return { picture, alt: picture.alt, errors: {}, parents: [crumb] }
  },
  post(ctx) {
    const alt = ctx.req.event.request!.postFormValue('alt')
    try {
      ctx.pb().collection('media').update(ctx.data.picture.id, { alt })
    } catch (e) {
      ctx.res.status(400)
      return { alt, ...refused(e) }
    }
    return ctx.res.redirect(home, { status: 303, flash: 'Saved.' })
  },
} satisfies pages.Handlers
