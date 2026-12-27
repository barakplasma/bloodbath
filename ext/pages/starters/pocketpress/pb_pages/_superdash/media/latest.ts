// The newest posts a visitor sees, for the editor to draw a "Latest posts" block with: { items: [{ title, excerpt, cover }] }
export default {
  get(ctx) {
    const { items } = ctx.pb().collection('posts').getList(1, 12, { filter: 'status = "published" && published_at <= @now', sort: '-published_at', skipTotal: true })
    return ctx.res.json({ items: items.map((p: any) => ({ title: p.title, excerpt: p.excerpt, cover: p.cover })) })
  },
} satisfies pages.Handlers
