// Turns a body (document.ts) into HTML. This is the site's guard against markup in content: tags are written only here,
// for the blocks listed here, and every piece of text and every address is checked and escaped again, however it got
// into the database. A block it doesn't know, or one with something wrong, is left out.
import { imageAddress, linkAddress } from './document'
import { authorNames, latest, longDate } from './site'

export type RenderOptions = {
  app: any
  /** In a public demo, links to sites a visitor chose are shown as text. */
  demo: boolean
  /** The cards of latestPosts, by how many and the level of their headings, for several bodies in one answer. */
  cards?: Map<string, string>
}

const escapes: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&#34;', "'": '&#39;' }

/** Text for HTML or XML: escaped, without the control characters neither may hold. Anything that isn't text is ''. */
export const escapeText = (v: any): string =>
  typeof v === 'string' ? v.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g, '').replace(/[&<>"']/g, (c) => escapes[c]) : ''

const pick = <T extends string>(v: any, values: readonly T[], otherwise: T): T => (values.includes(v) ? v : otherwise)
const list = (v: any): any[] => (Array.isArray(v) ? v : [])

/** The sites a demo links to, besides itself. */
const demoHosts = ['pocketone.dev', 'pockethost.io', 'github.com', 'pocketbase.io']

/** The attributes of a link, or '' when it can't be one. */
function linkAttributes(href: any, { app, demo }: RenderOptions): string {
  const address = linkAddress(href)
  if (!address) return ''
  const own = `href="${escapeText(address)}"`
  if (!/^https?:/i.test(address)) return demo && !/^[/#]/.test(address) ? '' : own
  if (!demo) return `${own} rel="noopener"`
  // Only a plain host counts: no user name, nothing after it that a browser could read another way.
  const host = (url: string) => /^https?:\/\/([a-z0-9.-]+(?::\d{1,5})?)(?=[/?#]|$)/i.exec(url)?.[1].toLowerCase() ?? ''
  const to = host(address)
  return to && (demoHosts.includes(to) || to === host(app.settings().meta.appURL)) ? `${own} rel="nofollow ugc noopener"` : ''
}

const maxDepth = 12
const maxNodes = 5000

/** The HTML of a post's or a page's body: the JSON as text, or already parsed. */
export function renderBody(body: any, options: RenderOptions): string {
  let doc = body
  if (typeof body === 'string') {
    try {
      doc = JSON.parse(body)
    } catch {
      return ''
    }
  }
  if (doc?.type !== 'doc') return ''

  let count = 0
  const cards = options.cards ?? new Map<string, string>()
  let heading = 1 // the level of the last heading, so the cards of latestPosts come one below it

  const marked = (n: any): string => {
    let html = escapeText(n.text)
    const marks = list(n.marks).map((m) => m?.type)
    if (marks.includes('code')) html = `<code>${html}</code>`
    if (marks.includes('strike')) html = `<s>${html}</s>`
    if (marks.includes('italic')) html = `<em>${html}</em>`
    if (marks.includes('bold')) html = `<strong>${html}</strong>`
    return html
  }

  const inline = (nodes: any): string => {
    let out = ''
    let open = '' // the attributes of the link being written: text with the same link shares one tag
    for (const n of list(nodes)) {
      if (++count > maxNodes) break
      if (n?.type !== 'text' && n?.type !== 'hardBreak') continue
      const href = list(n.marks).find((m) => m?.type === 'link')?.attrs?.href
      const link = href === undefined ? '' : linkAttributes(href, options)
      if (link !== open) {
        out += (open ? '</a>' : '') + (link ? `<a ${link}>` : '')
        open = link
      }
      out += n.type === 'hardBreak' ? '<br>' : marked(n)
    }
    return out + (open ? '</a>' : '')
  }

  const aligned = (attrs: any) => {
    const align = pick(attrs?.align, ['left', 'center', 'right'] as const, 'left')
    return align === 'left' ? '' : ` class="align-${align}"`
  }

  const button = (n: any): string => {
    const label = escapeText(n.attrs?.label)
    if (!label) return ''
    const link = linkAttributes(n.attrs?.href, options)
    return link ? `<a class="button button-${pick(n.attrs?.look, ['primary', 'secondary'] as const, 'primary')}" ${link}>${label}</a>` : `<span>${label}</span>`
  }

  const items = (n: any, depth: number) =>
    list(n.content).map((item) => (item?.type === 'listItem' && ++count <= maxNodes ? `<li>${blocks(item.content, depth + 1)}</li>` : '')).join('')

  const block = (n: any, depth: number): string => {
    const attrs = n?.attrs
    switch (n?.type) {
      case 'paragraph': {
        const html = inline(n.content)
        return html && `<p${aligned(attrs)}>${html}</p>`
      }
      case 'heading': {
        if (![2, 3, 4].includes(attrs?.level)) return ''
        const html = inline(n.content)
        if (!html) return ''
        heading = attrs.level
        return `<h${heading}${aligned(attrs)}>${html}</h${heading}>`
      }
      case 'bulletList':
        return `<ul>${items(n, depth)}</ul>`
      case 'orderedList':
        return `<ol${Number.isInteger(attrs?.start) && attrs.start >= 0 && attrs.start !== 1 ? ` start="${attrs.start}"` : ''}>${items(n, depth)}</ol>`
      case 'blockquote':
        return `<blockquote>${blocks(n.content, depth + 1)}</blockquote>`
      case 'codeBlock': {
        const language = typeof attrs?.language === 'string' && /^[a-z0-9+#-]{1,20}$/i.test(attrs.language) ? attrs.language : ''
        const code = list(n.content).map((t) => (t?.type === 'text' && ++count <= maxNodes ? escapeText(t.text) : '')).join('')
        return `<pre tabindex="0"${language && ` data-language="${language}"`}><code${language && ` class="language-${language}"`}>${code}</code></pre>`
      }
      case 'horizontalRule':
        return '<hr>'
      case 'image': {
        const src = imageAddress(attrs?.src)
        if (!src) return ''
        const caption = escapeText(attrs?.caption)
        return `<figure class="image image-${pick(attrs?.size, ['normal', 'wide', 'full'] as const, 'normal')}"><img src="${escapeText(src)}" alt="${escapeText(attrs?.alt)}" loading="lazy" decoding="async">${caption && `<figcaption>${caption}</figcaption>`}</figure>`
      }
      case 'callout': {
        const tone = pick(attrs?.tone, ['info', 'tip', 'warning'] as const, 'info')
        return `<div class="callout callout-${tone}" role="note"><p class="callout-label">${{ info: 'Note', tip: 'Tip', warning: 'Warning' }[tone]}</p>${blocks(n.content, depth + 1)}</div>`
      }
      case 'section': {
        const background = pick(attrs?.background, ['plain', 'tint', 'accent', 'dark'] as const, 'plain')
        // A section of the page runs from edge to edge; one inside another block is a box.
        return `<section class="${depth === 1 ? 'band' : 'box'} on-${background} is-${pick(attrs?.width, ['text', 'wide'] as const, 'text')}"><div class="inner">${blocks(n.content, depth + 1)}</div></section>`
      }
      case 'columns': {
        const columns = list(n.content).filter((c) => c?.type === 'column').slice(0, 4)
        if (!columns.length || depth >= maxDepth) return ''
        return `<div class="columns columns-${columns.length}">${columns.map((c) => (count++, `<div class="column">${blocks(c.content, depth + 2)}</div>`)).join('')}</div>`
      }
      case 'latestPosts': {
        const wanted = Number.isInteger(attrs?.count) ? Math.min(12, Math.max(1, attrs.count)) : 3
        count += 50 // it can be long, so a body can't hold hundreds of them
        const level = Math.min(heading + 1, 4), key = `${wanted} ${level}`
        if (!cards.has(key)) cards.set(key, postCards(options.app, latest(options.app, wanted), level))
        return cards.get(key)!
      }
      default:
        return ''
    }
  }

  const blocks = (nodes: any, depth: number): string => {
    if (depth > maxDepth) return ''
    let out = ''
    let row = '' // buttons that follow each other share a line
    let rowAlign = ''
    const endRow = () => {
      if (row) out += `<p class="buttons align-${rowAlign}">${row}</p>`
      row = ''
    }
    for (const n of list(nodes)) {
      if (++count > maxNodes) break
      if (n?.type === 'button') {
        const align = pick(n.attrs?.align, ['left', 'center', 'right'] as const, 'left')
        if (align !== rowAlign) endRow()
        rowAlign = align
        row += button(n)
      } else {
        endRow()
        out += block(n, depth)
      }
    }
    endRow()
    return out
  }

  return blocks(doc.content, 1)
}

/** Posts as cards, their titles as headings of the level given. The first is larger when lead is set. */
export function postCards(app: any, posts: any[], level: number, lead = false): string {
  if (!posts.length) return ''
  const names = authorNames(app, posts)
  const cards = posts.map((post, i) => {
    const large = lead && i === 0
    const cover = imageAddress(post.getString('cover'))
    const date = post.getString('published_at')
    const author = names[post.getString('author')]
    const excerpt = escapeText(post.getString('excerpt'))
    return (
      `<li class="card${large ? ' card-lead' : ''}${cover ? '' : ' card-plain'}">` +
      (cover ? `<div class="card-cover"><img src="${escapeText(cover)}" alt="${escapeText(post.getString('cover_alt'))}" loading="${large ? 'eager' : 'lazy'}" decoding="async"></div>` : '') +
      `<div class="card-text"><h${level} class="card-title"><a href="/blog/${encodeURIComponent(post.getString('slug'))}">${escapeText(post.getString('title'))}</a></h${level}>` +
      (excerpt && `<p class="card-excerpt">${excerpt}</p>`) +
      `<p class="meta">${date ? `<time datetime="${escapeText(date.slice(0, 10))}">${longDate(date)}</time>` : ''}${author ? `<span>${escapeText(author)}</span>` : ''}</p></div></li>`
    )
  })
  return `<ul class="cards${lead ? ' cards-lead' : ''}" role="list">${cards.join('')}</ul>`
}
