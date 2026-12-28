// What a record's page says about itself in <head>.
export function describePost(ctx: pages.Context, post: core.Record) {
  ctx.meta('title', post.getString('title'))
  ctx.meta('description', post.getString('excerpt'))
  ctx.meta('type', 'article')
  ctx.meta('image', post.getString('cover'))
  ctx.meta('imageAlt', post.getString('cover_alt'))
  ctx.meta('canonical', `/blog/${post.getString('slug')}`)
  const date = post.getString('published_at')
  if (date) ctx.meta('published', date.replace(' ', 'T'))
}

export function describePage(ctx: pages.Context, page: core.Record, address = `/${page.getString('slug')}`) {
  if (address !== '/') ctx.meta('title', page.getString('title')) // the home page is titled with the site's name
  ctx.meta('description', page.getString('description'))
  ctx.meta('canonical', address)
  const picture = firstPicture(JSON.parse(page.getString('body') || 'null')) // a page has no cover, so links to it show this
  if (picture) {
    ctx.meta('image', picture.src)
    ctx.meta('imageAlt', picture.alt || '')
  }
}

/** The attributes of the first picture in a body, at any depth. */
function firstPicture(node: any): { src: string; alt?: string } | undefined {
  if (node?.type === 'image') return node.attrs
  for (const child of node?.content ?? []) {
    const found = firstPicture(child)
    if (found) return found
  }
}
