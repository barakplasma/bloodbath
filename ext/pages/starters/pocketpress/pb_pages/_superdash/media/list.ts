// The pictures for the editor's picker: GET /_/media/list?page= -> { items: [{ id, src, thumb, alt }], page, last }
import { list } from './_private/media'

export default {
  get(ctx) {
    const { items, page, last } = list(ctx, 40)
    return ctx.res.json({ items: items.map(({ id, src, thumb, alt }) => ({ id, src, thumb, alt })), page, last })
  },
} satisfies pages.Handlers
