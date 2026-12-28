// Short ways to write a body (../document.ts) by hand. In text, `code`, **bold**, *italic* and [a link](/address) work.
import type { Mark, Node } from '../document'

const mark: [RegExp, (m: RegExpExecArray) => [string, Mark]][] = [
  [/`([^`]+)`/, (m) => [m[1], { type: 'code' }]],
  [/\[([^\]]+)\]\(([^)]+)\)/, (m) => [m[1], { type: 'link', attrs: { href: m[2] } }]],
  [/\*\*([^*]+)\*\*/, (m) => [m[1], { type: 'bold' }]],
  [/\*([^*]+)\*/, (m) => [m[1], { type: 'italic' }]],
]

function inline(text: string): Node[] {
  let first: { at: RegExpExecArray; make: (m: RegExpExecArray) => [string, Mark] } | undefined
  for (const [pattern, make] of mark) {
    const at = pattern.exec(text)
    if (at && (!first || at.index < first.at.index)) first = { at, make }
  }
  const plain = (t: string): Node[] => (t ? [{ type: 'text', text: t }] : [])
  if (!first) return plain(text)
  const [inner, m] = first.make(first.at)
  return [...plain(text.slice(0, first.at.index)), { type: 'text', text: inner, marks: [m] }, ...inline(text.slice(first.at.index + first.at[0].length))]
}

type Align = { align?: 'left' | 'center' | 'right' }
const blocks = (list: (Node | string)[]): Node[] => list.map((b) => (typeof b === 'string' ? p(b) : b))
const item = (content: (Node | string)[]): Node => ({ type: 'listItem', content: blocks(content) })

export const doc = (...content: (Node | string)[]): Node => ({ type: 'doc', content: blocks(content) })
export const p = (text: string, attrs?: Align): Node => ({ type: 'paragraph', ...(attrs && { attrs }), content: inline(text) })
export const h2 = (text: string, attrs?: Align): Node => ({ type: 'heading', attrs: { level: 2, ...attrs }, content: inline(text) })
export const h3 = (text: string, attrs?: Align): Node => ({ type: 'heading', attrs: { level: 3, ...attrs }, content: inline(text) })
/** Each item is a line of text, or a list of blocks. */
export const ul = (...items: (string | (Node | string)[])[]): Node => ({ type: 'bulletList', content: items.map((i) => item([i].flat())) })
export const ol = (...items: (string | (Node | string)[])[]): Node => ({ type: 'orderedList', attrs: { start: 1 }, content: items.map((i) => item([i].flat())) })
export const quote = (...content: (Node | string)[]): Node => ({ type: 'blockquote', content: blocks(content) })
export const code = (language: string, text: string): Node => ({ type: 'codeBlock', attrs: { language }, content: [{ type: 'text', text }] })
export const rule: Node = { type: 'horizontalRule' }
export const image = (src: string, alt: string, more: { caption?: string; size?: 'normal' | 'wide' | 'full' } = {}): Node => ({ type: 'image', attrs: { src, alt, ...more } })

// for pages
export const button = (label: string, href: string, more: { look?: 'primary' | 'secondary' } & Align = {}): Node => ({ type: 'button', attrs: { label, href, ...more } })
export const callout = (tone: 'info' | 'tip' | 'warning', ...content: (Node | string)[]): Node => ({ type: 'callout', attrs: { tone }, content: blocks(content) })
export const section = (background: 'plain' | 'tint' | 'accent' | 'dark', width: 'text' | 'wide', ...content: (Node | string)[]): Node => ({ type: 'section', attrs: { background, width }, content: blocks(content) })
export const columns = (...cols: (Node | string)[][]): Node => ({ type: 'columns', content: cols.map((c): Node => ({ type: 'column', content: blocks(c) })) })
export const latestPosts = (count: number): Node => ({ type: 'latestPosts', attrs: { count } })
