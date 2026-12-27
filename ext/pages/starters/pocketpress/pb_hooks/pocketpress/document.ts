// The body of a post or a page: a tree of blocks, as the editor (editor/) saves it. It's never HTML, so nothing a writer
// types can become a tag or a script: render.ts makes the HTML, from the blocks and attributes listed here only.

export type Mark =
  | { type: 'bold' | 'italic' | 'strike' | 'code' }
  | { type: 'link'; attrs: { href: string } }

export type Align = 'left' | 'center' | 'right'

export type Node =
  | { type: 'doc'; content: Node[] }
  | { type: 'text'; text: string; marks?: Mark[] }
  | { type: 'hardBreak' }
  | { type: 'paragraph'; attrs?: { align?: Align }; content?: Node[] }
  | { type: 'heading'; attrs: { level: 2 | 3 | 4; align?: Align }; content?: Node[] }
  | { type: 'bulletList' | 'listItem' | 'blockquote'; content: Node[] }
  | { type: 'orderedList'; attrs?: { start?: number }; content: Node[] }
  | { type: 'codeBlock'; attrs?: { language?: string }; content?: Node[] }
  | { type: 'horizontalRule' }
  | { type: 'image'; attrs: { src: string; alt?: string; caption?: string; size?: 'normal' | 'wide' | 'full' } }
  // for layouts
  | { type: 'button'; attrs: { label: string; href: string; look?: 'primary' | 'secondary'; align?: Align } }
  | { type: 'callout'; attrs?: { tone?: 'info' | 'tip' | 'warning' }; content: Node[] }
  | { type: 'section'; attrs?: { background?: 'plain' | 'tint' | 'accent' | 'dark'; width?: 'text' | 'wide' }; content: Node[] }
  | { type: 'columns'; content: Node[] } // two to four columns
  | { type: 'column'; content: Node[] }
  | { type: 'latestPosts'; attrs?: { count?: number } } // 1 to 12

const align: Align[] = ['left', 'center', 'right']
const one = (values: any[]) => (v: any) => v == null || values.includes(v)
const text = (max: number) => (v: any) => v == null || (typeof v === 'string' && v.length <= max)
const whole = (min: number, max: number) => (v: any) => v == null || (Number.isInteger(v) && v >= min && v <= max)

/** Every block, with the attributes it may have and what may be in it. */
const blocks: Record<string, { attrs?: Record<string, (v: any) => boolean>; inside?: 'inline' | 'text' | 'blocks' | string[] }> = {
  paragraph: { attrs: { align: one(align) }, inside: 'inline' },
  heading: { attrs: { level: (v) => [2, 3, 4].includes(v), align: one(align) }, inside: 'inline' },
  bulletList: { inside: ['listItem'] },
  orderedList: { attrs: { start: whole(0, 100000), type: one([]) }, inside: ['listItem'] },
  listItem: { inside: 'blocks' },
  blockquote: { inside: 'blocks' },
  codeBlock: { attrs: { language: (v) => v == null || typeof v === 'string' && /^[a-z0-9+#-]{0,20}$/i.test(v) }, inside: 'text' },
  horizontalRule: {},
  image: { attrs: { src: (v) => imageAddress(v) !== '', alt: text(300), caption: text(300), size: one(['normal', 'wide', 'full']) } },
  button: { attrs: { label: text(80), href: (v) => linkAddress(v) !== '', look: one(['primary', 'secondary']), align: one(align) } },
  callout: { attrs: { tone: one(['info', 'tip', 'warning']) }, inside: 'blocks' },
  section: { attrs: { background: one(['plain', 'tint', 'accent', 'dark']), width: one(['text', 'wide']) }, inside: 'blocks' },
  columns: { inside: ['column'] },
  column: { inside: 'blocks' },
  latestPosts: { attrs: { count: whole(1, 12) } },
}

/** The address when a link may have it, else ''. Schemes that run code (javascript:, data:) aren't in the list. */
export function linkAddress(href: any): string {
  if (typeof href !== 'string' || href.length > 2000 || /[\u0000-\u0020\\]/.test(href)) return ''
  return /^(https?:\/\/[^/]|mailto:[^/]|tel:[+0-9]|#|\/(?!\/))/i.test(href) ? href : ''
}

/** The address when it's one of the site's own images, else ''. A picture on another server could watch the readers. */
export function imageAddress(src: any): string {
  if (typeof src !== 'string') return ''
  return (/^\/api\/files\/media\/[a-z0-9]{15}\/[\w.-]{1,200}$/.test(src) || /^\/assets\/[\w./-]{1,200}$/.test(src)) && !src.includes('..') ? src : ''
}

const maxDepth = 12
export const maxNodes = 5000

/** What's wrong with a body, or '' when nothing is. */
export function problem(body: any): string {
  let count = 0
  const inline = (nodes: any, plain: boolean): string => {
    if (!Array.isArray(nodes)) return 'Its content has to be a list.'
    for (const n of nodes) {
      if (++count > maxNodes) return 'It has too many parts.'
      if (n?.type === 'hardBreak' && !plain) continue
      if (n?.type !== 'text' || typeof n.text !== 'string') return `"${n?.type}" can't be in a line of text.`
      if (n.marks != null && !Array.isArray(n.marks)) return 'Its text has formatting that isn\'t a list.'
      for (const m of n.marks ?? []) {
        if (plain) return "Code can't have formatting."
        if (m?.type === 'link' ? !linkAddress(m.attrs?.href) : !['bold', 'italic', 'strike', 'code'].includes(m?.type)) {
          return m?.type === 'link' ? "One of its links has an address that isn't allowed." : `"${m?.type}" isn't a kind of formatting.`
        }
      }
    }
    return ''
  }
  const check = (nodes: any, allowed: string[] | undefined, depth: number): string => {
    if (!Array.isArray(nodes)) return 'Its content has to be a list of blocks.'
    if (depth > maxDepth) return 'Its blocks are too deep inside each other.'
    for (const n of nodes) {
      if (++count > maxNodes) return 'It has too many parts.'
      const kind = typeof n?.type === 'string' && Object.hasOwn(blocks, n.type) ? blocks[n.type] : undefined
      if (!kind || (allowed ? !allowed.includes(n.type) : ['listItem', 'column'].includes(n.type))) return `"${n?.type}" can't be there.`
      const attrs = n.attrs ?? {}
      for (const name of Object.keys(attrs)) {
        if (!Object.hasOwn(kind.attrs ?? {}, name)) return `A ${n.type} has no "${name}".`
      }
      for (const [name, ok] of Object.entries(kind.attrs ?? {})) {
        if (!ok(attrs[name])) return n.type === 'image' && name === 'src' ? 'Upload pictures to Media: one from another site can\'t be used.' : `A ${n.type}'s ${name} isn't allowed.`
      }
      if (n.type === 'columns' && !(n.content?.length >= 2 && n.content.length <= 4)) return 'A row has two to four columns.'
      const wrong = !kind.inside ? (n.content?.length ? `A ${n.type} has nothing inside.` : '')
        : kind.inside === 'inline' || kind.inside === 'text' ? inline(n.content ?? [], kind.inside === 'text')
        : check(n.content, Array.isArray(kind.inside) ? kind.inside : undefined, depth + 1)
      if (wrong) return wrong
    }
    return ''
  }
  if (body == null || body === '') return ''
  if (body.type !== 'doc') return 'It has to be a document from the editor.'
  return check(body.content ?? [], undefined, 1)
}

/** The body's text, for an excerpt or a reading time. */
export function plainText(body: any, max = 100000): string {
  let out = ''
  const walk = (n: any) => {
    if (out.length > max) return
    if (n?.type === 'text') out += n.text
    for (const c of n?.content ?? []) walk(c)
    if (n?.content && n.type !== 'text') out += ' '
  }
  walk(body)
  return out.replace(/\s+/g, ' ').trim().slice(0, max)
}

/** The excerpt a post gets from its text when it has none of its own. */
export function excerptOf(body: any): string {
  const text = plainText(body, 400)
  return text.length > 180 ? text.slice(0, 180).replace(/\s+\S*$/, '') + '…' : text
}
