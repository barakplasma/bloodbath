// A body (document.ts) as Markdown, and back. Nothing in it can get lost: what Markdown has no form for is written as a
// "::block" line that holds the block as it's saved. HTML isn't part of it, so a tag is refused and never becomes one.
// The README lists the forms ("Markdown").
import { maxNodes, type Mark, type Node } from './document'

/** The most text fromMarkdown reads. */
export const longest = 300000

type Attrs = Record<string, any>
type Line = { s: string; n: number }

/** Why the text can't be a body, in words for whoever wrote it. */
class Refused extends Error {}
const refuse = (line: number, why: string): never => {
  throw new Refused(`Line ${line}: ${why.slice(0, 300)}`)
}

// Everything here takes time that grows no faster than the text does: the app's other requests wait meanwhile. So no regex
// has a repeat that can start anywhere, such as / +$/, and what looks ahead stops after a while.

/** The body Markdown stands for, or what's wrong with it. document.ts still has to check the body. */
export function fromMarkdown(text: string): { body: Node; problem?: undefined } | { body?: undefined; problem: string } {
  if (text.length > longest) return { problem: `It's longer than ${longest} characters.` }
  try {
    return { body: { type: 'doc', content: filled(read(text)) } }
  } catch (e) {
    if (e instanceof Refused) return { problem: e.message }
    throw e
  }
}

/** The Markdown of a body, which fromMarkdown reads back as the same body. */
export function toMarkdown(body: any): string {
  const nodes: any[] = body?.content ?? []
  const text = writeAll(nodes, true)
  return nodes.length === 1 || means(text, nodes) ? text : // one block was read back already
     nodes.map(asJson).join('\n\n')
}

/** Whether two bodies are the same to a reader: attributes left out or at their default, and how text is cut up, don't count. */
export const sameBody = (a: any, b: any): boolean => JSON.stringify(canonAll(a?.content)) === JSON.stringify(canonAll(b?.content))

// ---- reading: blocks ----

const paragraph: Node = { type: 'paragraph' }
const filled = (content: Node[]): Node[] => (content.length ? content : [paragraph])
const read = (text: string): Node[] => {
  wasted = made = lined = signs = 0
  return new Reader(text.replace(/\r\n?/g, '\n').split('\n').map((s, i) => ({ s, n: i + 1 })), 1).all()
}

/** How many signs were read for links that turned out not to be any, in the whole text. */
let wasted = 0
/** How many blocks there are so far, lines (one in a list or a quote is read again there), and runs of * _ ~. */
let made = 0, lined = 0, signs = 0

/** How far a line is indented, a tab being up to four spaces. */
function indentOf(s: string): number {
  let width = 0
  for (let i = 0; i < s.length; i++) {
    if (s[i] === ' ') width++
    else if (s[i] === '\t') width += 4 - (width % 4)
    else break
  }
  return width
}

/** The line without its first spaces, at most this many. */
function outdent(s: string, by: number): string {
  if (!by || (s[0] !== ' ' && s[0] !== '\t')) return s
  let width = 0, i = 0
  while (i < s.length && width < by && (s[i] === ' ' || s[i] === '\t')) width += s[i++] === ' ' ? 1 : 4 - (width % 4)
  return ' '.repeat(Math.max(0, width - by)) + s.slice(i)
}

/** Whether a line with this sign first can start a block that isn't a paragraph. */
const special = (c: string): boolean => '[!:`~#>-+*_0123456789'.includes(c)

const isRule = (s: string): boolean => {
  const marks = s.replace(/[ \t]/g, '')
  return marks.length >= 3 && (/^-+$/.test(marks) || /^\*+$/.test(marks) || /^_+$/.test(marks))
}
const headingOf = (s: string) => /^#{1,6}(?=[ \t]|$)/.exec(s)?.[0]
const fenceOf = (s: string) => {
  const mark = /^(?:`{3,}|~{3,})/.exec(s)?.[0]
  return mark && !(mark[0] === '`' && s.includes('`', mark.length)) ? mark : undefined
}
/** A list's marker: "-", "*", "+", "1." or "1)". */
const markerOf = (s: string) => {
  const mark = /^(?:[-+*]|\d{1,9}[.)])(?=[ \t]|$)/.exec(s)?.[0]
  if (!mark) return undefined
  return { mark, kind: mark.slice(-1), start: mark.length > 1 ? parseInt(mark, 10) : undefined, rest: s.slice(mark.length) }
}

const callouts: Record<string, string> = { info: 'info', note: 'info', tip: 'tip', warning: 'warning' }

/** The blocks of some lines. A list's items and a quote are read again as lines of their own. */
class Reader {
  i = 0
  base = 0 // how far the lines of the ::: block being read are indented
  lines: Line[]
  depth: number
  constructor(lines: Line[], depth: number) {
    this.lines = lines
    this.depth = depth
    if (depth > 13) refuse(lines[0]?.n ?? 1, 'Its blocks are too deep inside each other.')
    if ((lined += lines.length) > 200000) refuse(lines[0]?.n ?? 1, 'It has too many lines.')
  }

  get line(): string { return outdent(this.lines[this.i].s, this.base) }
  get n(): number { return this.lines[Math.min(this.i, this.lines.length - 1)].n }
  at(i: number): string { return outdent(this.lines[i].s, this.base) }

  all(): Node[] {
    const blocks = this.blocks(0)
    if (this.i < this.lines.length) refuse(this.n, 'This ::: closes nothing.')
    return blocks
  }

  /** Blocks up to the end, or up to the ::: that closes the block they're in. */
  blocks(inside: number): Node[] {
    if (this.depth + inside > 13) refuse(this.n, 'Its blocks are too deep inside each other.')
    const out: Node[] = []
    while (this.i < this.lines.length) {
      const line = this.line, s = line.trim()
      if (s && ++made > maxNodes) refuse(this.n, 'It has too many parts.')
      if (!s) this.i++
      else if (indentOf(line) >= 4) out.push(this.indented())
      else if (!special(s[0])) out.push(this.paragraph())
      else if (s === ':::') return out
      else if (s.startsWith(':::')) out.push(this.container(s, inside))
      else if (/^::[a-z{ ]/i.test(s)) out.push(this.leaf(s))
      else if (fenceOf(s)) out.push(this.fence(fenceOf(s)!))
      else if (headingOf(s)) out.push(this.heading(s))
      else if (isRule(s)) (out.push({ type: 'horizontalRule' }), this.i++)
      else if (s[0] === '>') out.push(this.quote())
      else if (markerOf(s)) out.push(this.list())
      else {
        const one = alone(s, this.n)
        if (one) this.i++
        out.push(one ?? this.paragraph())
      }
    }
    return out
  }

  /** Whether a line starts a block, also right below a line of text. */
  starts(line: string): boolean {
    if (indentOf(line) >= 4) return false
    const s = line.trim()
    if (!s || !special(s[0])) return false
    const item = markerOf(s)
    return s.startsWith(':::') || /^::[a-z{ ]/i.test(s) || !!fenceOf(s) || !!headingOf(s) || isRule(s) || s[0] === '>' ||
      (!!item && !!item.rest.trim() && (item.start ?? 1) === 1) || !!alone(s, this.n)
  }

  indented(): Node {
    const code: string[] = []
    while (this.i < this.lines.length && (!this.line.trim() || indentOf(this.line) >= 4)) (code.push(outdent(this.line, 4)), this.i++)
    while (!code[code.length - 1].trim()) code.pop()
    return codeBlock('', code.join('\n'))
  }

  fence(mark: string): Node {
    const from = this.n, indent = indentOf(this.line), code: string[] = []
    const language = this.line.trim().slice(mark.length).trim().split(/\s/)[0]
    for (this.i++; this.i < this.lines.length; this.i++) {
      const line = this.line, s = line.trim()
      if (s.length >= mark.length && s === mark[0].repeat(s.length) && indentOf(line) < 4) {
        this.i++
        return codeBlock(language, code.join('\n'))
      }
      code.push(outdent(line, indent))
    }
    return refuse(from, 'This code block has no line that ends it.')
  }

  heading(s: string): Node {
    const level = headingOf(s)!.length, n = this.n
    if (level === 1) refuse(n, 'Headings start at ##: the title is the only one above them, and it has a field of its own.')
    if (level > 4) refuse(n, 'Headings go from ## to ####.')
    this.i++
    const { text, align } = aligned(s.slice(level).trim())
    // "## Title ##" is "Title"
    let end = text.length
    while (text[end - 1] === '#') end--
    const closed = end === 0 || (end < text.length && /[ \t]/.test(text[end - 1])) ? text.slice(0, end).trim() : text
    return { type: 'heading', attrs: { level: level as 2, ...align }, ...inlineContent(closed, n) }
  }

  quote(): Node {
    const inner: Line[] = []
    for (; this.i < this.lines.length; this.i++) {
      const line = this.line, s = line.trim()
      if (s[0] === '>' && indentOf(line) < 4) {
        const at = line.indexOf('>') + 1
        inner.push({ s: line.slice(line[at] === ' ' ? at + 1 : at), n: this.n })
      }
      else if (s && inner[inner.length - 1].s.trim() && !this.starts(line) && !markerOf(s)) inner.push({ s, n: this.n }) // the paragraph goes on
      else break
    }
    return { type: 'blockquote', content: filled(new Reader(inner, this.depth + 1).all()) }
  }

  list(): Node {
    const first = markerOf(this.line.trim())!, indent = indentOf(this.line), items: Node[] = []
    while (this.i < this.lines.length) {
      const line = this.line, item = markerOf(line.trim())
      if (!item || item.kind !== first.kind || Math.abs(indentOf(line) - indent) > 1 || isRule(line.trim())) break
      const spaces = indentOf(item.rest), offset = indentOf(line) + item.mark.length + (spaces > 4 || !item.rest.trim() ? 1 : Math.max(1, spaces))
      const inner: Line[] = [{ s: outdent(item.rest, spaces > 4 ? 1 : 4), n: this.n }]
      for (this.i++; this.i < this.lines.length; this.i++) {
        let next = this.i
        while (next < this.lines.length && !this.at(next).trim()) next++
        if (next === this.lines.length) break
        const after = this.at(next), belongs = indentOf(after) >= indent + 2
        if (next > this.i) { // empty lines: the item goes on when the next line is indented
          if (!belongs) break
          for (; this.i < next; this.i++) inner.push({ s: '', n: this.n })
        }
        if (belongs) inner.push({ s: outdent(after, offset), n: this.n })
        else if (inner[inner.length - 1].s.trim() && !markerOf(after.trim()) && !this.starts(after)) inner.push({ s: after.trim(), n: this.n })
        else break
      }
      items.push({ type: 'listItem', content: filled(new Reader(inner, this.depth + 2).all()) })
      let next = this.i
      while (next < this.lines.length && !this.at(next).trim()) next++
      this.i = next
    }
    if (first.start === undefined) return { type: 'bulletList', content: items }
    return { type: 'orderedList', attrs: { start: first.start }, content: items }
  }

  container(s: string, inside: number): Node {
    const n = this.n, { name, attrs } = directive(s.slice(3), n)
    const outer = this.base
    this.i++
    let next = this.i
    while (next < this.lines.length && !this.at(next).trim()) next++
    if (next < this.lines.length) this.base += indentOf(this.at(next))
    const content = this.blocks(inside + 1)
    if (this.i >= this.lines.length) refuse(n, `This :::${name} has no ::: line that closes it.`)
    this.i++
    this.base = outer
    if (name === 'section') return { type: 'section', attrs: only(attrs, ['background', 'width'], ':::section', n), content: filled(content) }
    if (name === 'columns') return (only(attrs, [], ':::columns', n), { type: 'columns', content })
    if (name === 'column') return (only(attrs, [], ':::column', n), { type: 'column', content: filled(content) })
    if (Object.hasOwn(callouts, name)) return (only(attrs, [], ':::' + name, n), { type: 'callout', attrs: { tone: callouts[name] as 'info' }, content: filled(content) })
    return refuse(n, `There's no :::${name}. There are section, columns, column, info, tip and warning.`)
  }

  leaf(s: string): Node {
    const n = this.n
    this.i++
    if (s.startsWith('::block')) {
      try {
        const node = JSON.parse(s.slice(7))
        if (node && typeof node === 'object') return node
      } catch {}
      return refuse(n, "This ::block line isn't whole. Leave it as it was, or delete it.")
    }
    const { name, attrs } = directive(s.slice(2), n)
    if (name !== 'latest-posts') return refuse(n, `There's no ::${name}. There's ::latest-posts{count=3}.`)
    const { count = '3' } = only(attrs, ['count'], '::latest-posts', n)
    return { type: 'latestPosts', attrs: { count: Number(count) } }
  }

  paragraph(): Node {
    const n = this.n, lines: string[] = []
    for (; this.i < this.lines.length; this.i++) {
      const line = this.line, s = line.trim()
      if (!s) break
      if (lines.length && (s[0] === '=' || s[0] === '|' || special(s[0]))) {
        if (/^=+$/.test(s)) refuse(n, 'Headings start at ##: the title is the only one above them, and it has a field of its own.')
        if (/^-+$/.test(s)) {
          this.i++
          const { text, align } = aligned(lines.join('\n').trim())
          return { type: 'heading', attrs: { level: 2, ...align }, ...inlineContent(text, n) }
        }
        if (/^[-|: \t]+$/.test(s) && s.includes('|') && s.includes('-') && lines[lines.length - 1].includes('|')) {
          refuse(n, "There's no block for a table. Use a list, or columns on a page.")
        }
        if (this.starts(line)) break
      }
      lines.push(line.trimStart())
    }
    const { text, align } = aligned(lines.join('\n').trim())
    return { type: 'paragraph', ...(align.align && { attrs: align }), ...inlineContent(text, n) }
  }
}

const codeBlock = (language: string, text: string): Node => ({ type: 'codeBlock', attrs: { language }, ...(text && { content: [{ type: 'text', text }] }) })
const inlineContent = (text: string, n: number): { content?: Node[] } => (text ? { content: inline(text, n) } : {})

/** The text without an {align=...} at its end. */
function aligned(text: string): { text: string; align: { align?: any } } {
  const m = /\{align=(left|center|right)\}$/.exec(text)
  if (!m || text[m.index - 1] === '\\') return { text, align: {} }
  return { text: text.slice(0, m.index).trimEnd(), align: { align: m[1] } }
}

/** A picture or a button, which have a line of their own. */
function alone(s: string, n: number): Node | undefined {
  const picture = s.startsWith('![')
  if (!picture && s[0] !== '[') return undefined
  if (!picture && !s.endsWith('}')) return undefined
  const link = linkAt(s, picture ? 1 : 0)
  if (!link) return undefined
  const rest = s.slice(link.end).trim()
  if (picture) {
    if (rest && rest[0] !== '{') return undefined
    const attrs = rest ? only(attributes(rest, n), ['size'], 'A picture', n) : {}
    return { type: 'image', attrs: { src: link.href, alt: plain(link.label), ...(link.title && { caption: plain(link.title) }), ...attrs } }
  }
  if (!/^\{ *button[ }]/.test(rest)) return undefined
  const { button: _, ...attrs } = attributes(rest, n)
  return { type: 'button', attrs: { label: plain(link.label), href: link.href, ...only(attrs, ['look', 'align'], 'A button', n) } as any }
}

/** "name{key=value}" */
function directive(text: string, n: number): { name: string; attrs: Attrs } {
  const s = text.trim(), name = /^[a-z-]*/i.exec(s)![0], rest = s.slice(name.length).trim()
  return { name: name.toLowerCase(), attrs: rest ? attributes(rest, n) : {} }
}

/** {key=value other="two words" flag} */
function attributes(text: string, n: number): Attrs {
  const out: Attrs = {}
  if (text[0] === '{' && text.endsWith('}')) {
    const inner = text.slice(1, -1).trim(), one = /([a-z]+)(?:=(?:"([^"]*)"|([^\s"{}]+)))?(?:\s+|$)/iy
    let at = 0
    while (at < inner.length) {
      one.lastIndex = at
      const m = one.exec(inner)
      if (!m) break
      out[m[1]] = m[2] ?? m[3] ?? true
      at = one.lastIndex
    }
    if (at >= inner.length) return out
  }
  return refuse(n, 'Settings are written as {name=value other=value}, at the end of the line.')
}

function only(attrs: Attrs, names: string[], what: string, n: number): any {
  for (const name of Object.keys(attrs)) {
    if (!names.includes(name)) refuse(n, `${what} has no "${name}".` + (names.length ? ` It can have ${names.join(' and ')}.` : ''))
  }
  return attrs
}

// ---- reading: a line of text ----

const punctuation = /[!-/:-@[-`{-~]/
const plain = (s: string): string => s.replace(/\\([!-/:-@[-`{-~])/g, '$1')

/** The end of a link's address and title: s[i] is the "(" after its text. */
function addressAt(s: string, i: number): { href: string; title: string; end: number } | undefined {
  i++
  const gap = () => {
    const end = i + 1000
    while (i < end && (s[i] === ' ' || s[i] === '\n')) i++
  }
  gap()
  let href = '', from = i
  if (s[i] === '<') {
    while (++i < s.length && s[i] !== '>' && s[i] !== '\n' && i - from < 2100) if (s[i] === '\\' && punctuation.test(s[i + 1] ?? '')) i++
    if (s[i] !== '>') return undefined
    href = plain(s.slice(from + 1, i++))
  } else {
    let open = 0
    for (; i < s.length && i - from < 2100; i++) {
      const c = s[i]
      if (c === '\\' && punctuation.test(s[i + 1] ?? '')) i++
      else if (c === '(') open++
      else if (c === ')' && !open--) break
      else if (c === ' ' || c === '\n') break
    }
    href = plain(s.slice(from, i))
  }
  gap()
  let title = ''
  if (s[i] === '"' || s[i] === "'") {
    const quote = s[i]
    from = i
    while (++i < s.length && s[i] !== quote && i - from < 2100) if (s[i] === '\\') i++
    if (s[i] !== quote) return undefined
    title = s.slice(from + 1, i++)
    gap()
  }
  return s[i] === ')' ? { href, title, end: i + 1 } : undefined
}

/** The whole link whose "[" is at i. */
function linkAt(s: string, i: number) {
  const from = i + 1
  let open = 0
  for (; i < s.length; i++) {
    if (s[i] === '\\') i++
    else if (s[i] === '[') open++
    else if (s[i] === ']' && !--open) break
  }
  const address = s[i] === ']' && s[i + 1] === '(' ? addressAt(s, i + 1) : undefined
  return address && { label: s.slice(from, i), ...address }
}

const styles = ['bold', 'italic', 'strike'] as const
type Style = (typeof styles)[number]

/** A line of text as text nodes, the way CommonMark reads emphasis, links and code. */
function inline(s: string, n: number): Node[] {
  type Part = { text: string; code?: boolean; br?: boolean }
  const parts: Part[] = []
  // Formatting is kept as changes: +1 at the part after the one that opens it, -1 at the one that closes it.
  const changes: Record<Style, Map<number, number>> = { bold: new Map(), italic: new Map(), strike: new Map() }
  const mark = (style: Style, open: number, close: number) => {
    const c = changes[style]
    c.set(open + 1, (c.get(open + 1) ?? 0) + 1)
    c.set(close, (c.get(close) ?? 0) - 1)
  }
  const links = new Map<number, string>(), linkEnds = new Set<number>()

  // runs of *, _ and ~~, as a list each can be taken out of
  type Run = { part: number; c: string; size: number; left: number; opens: boolean; closes: boolean; prev?: Run; next?: Run }
  let last: Run | undefined
  const runs: Run[] = []
  const drop = (r: Run) => {
    if (r.prev) r.prev.next = r.next
    if (r.next) r.next.prev = r.prev
    else last = r.prev
  }
  const pairUp = (after: Run | undefined) => {
    const none = new Map<string, number>() // up to this part, nothing opens what the key says
    let closer = after ? after.next : last
    if (!after) while (closer?.prev) closer = closer.prev
    while (closer) {
      const next: Run | undefined = closer.next
      if (!closer.closes) { closer = next; continue }
      const key = `${closer.c}${closer.opens}${closer.size % 3}`
      const until = none.get(key) ?? -1
      let opener = closer.prev
      while (opener && opener !== after && opener.part > until) {
        const odd = closer.c !== '~' && (opener.closes || closer.opens) && (opener.size + closer.size) % 3 === 0 && (opener.size % 3 !== 0 || closer.size % 3 !== 0)
        if (opener.c === closer.c && opener.opens && !odd) break
        opener = opener.prev
      }
      if (!opener || opener === after || opener.part <= until) {
        none.set(key, closer.part - 1)
        if (!closer.opens) drop(closer)
        closer = next
        continue
      }
      for (let r = closer.prev; r && r !== opener; r = r.prev) drop(r)
      const two = opener.left >= 2 && closer.left >= 2 ? 2 : 1
      mark(closer.c === '~' ? 'strike' : two === 2 ? 'bold' : 'italic', opener.part, closer.part)
      opener.left -= two
      closer.left -= two
      if (!opener.left) drop(opener)
      if (!closer.left) {
        drop(closer)
        closer = next
      }
    }
    // what's left opens and closes nothing
    if (after) (after.next = undefined, last = after)
    else last = undefined
  }

  let brackets: { part: number; run: Run | undefined; picture: boolean }[] = []
  // where runs of backticks of each length are, found once
  const ticks = new Map<number, number[]>()
  for (const m of s.matchAll(/`+/g)) {
    const at = ticks.get(m[0].length)
    if (at) at.push(m.index)
    else ticks.set(m[0].length, [m.index])
  }
  const seen = new Map<number, number>()

  let text: string[] = [], i = 0, spaces = 0 // the spaces just before a line's end
  const flush = () => { if (text.length) (parts.push({ text: text.join('') }), text = []) }
  const add = (part: Part): number => (flush(), parts.push(part) - 1)

  while (i < s.length) {
    const c = s[i]
    if (c === '\\') {
      const next = s[i + 1]
      if (next === '\n') (add({ text: '', br: true }), i += 2)
      else if (next && punctuation.test(next)) (text.push(next), i += 2)
      else (text.push(c), i++)
      while (next === '\n' && s[i] === ' ') i++
    } else if (c === '\n') {
      if (spaces >= 2) add({ text: '', br: true })
      else text.push(' ')
      spaces = 0
      i++
      while (s[i] === ' ') i++
    } else if (c === '`') {
      let size = 1
      while (s[i + size] === '`') size++
      const at = ticks.get(size)!
      let k = seen.get(size) ?? 0
      while (k < at.length && at[k] <= i) k++
      seen.set(size, k)
      if (k === at.length) (text.push(s.slice(i, i + size)), i += size)
      else {
        let code = s.slice(i + size, at[k]).replace(/\n/g, ' ')
        if (code.length > 2 && code[0] === ' ' && code.endsWith(' ') && code.trim()) code = code.slice(1, -1)
        add({ text: code, code: true })
        i = at[k] + size
      }
    } else if (c === '<') {
      const m = /[hmt]/i.test(s[i + 1] ?? '') && /^<((?:https?:\/\/|mailto:|tel:)[^\s<>]{1,2000})>/i.exec(s.slice(i, i + 2100))
      if (m) {
        links.set(add({ text: m[1].replace(/^(mailto|tel):/i, '') }), m[1])
        linkEnds.add(parts.length)
        i += m[0].length
      } else if (/[a-z/!?]/i.test(s[i + 1] ?? '')) {
        refuse(n, "HTML isn't used here. Write \\< to show a < sign, or put it between backticks as code.")
      } else (text.push(c), i++)
    } else if (c === '*' || c === '_' || (c === '~' && s[i + 1] === '~')) {
      let size = 1
      while (s[i + size] === c) size++
      const before = s[i - 1] ?? ' ', after = s[i + size] ?? ' '
      if (c === '_' && /[a-z0-9]/i.test(before) && /[a-z0-9]/i.test(after)) { // in a word it's a sign like any other
        text.push(s.slice(i, i + size))
        i += size
        continue
      }
      const space = (x: string) => /\s/.test(x), sign = (x: string) => /[\p{P}\p{S}]/u.test(x)
      const left = !space(after) && (!sign(after) || space(before) || sign(before))
      const right = !space(before) && (!sign(before) || space(after) || sign(after))
      if (++signs > 20000) refuse(n, 'It has too many * _ and ~ signs. Write \\ before those that are only signs.')
      const run: Run = {
        part: add({ text: c.repeat(size) }), c, size, left: size, prev: last,
        opens: left && (c !== '_' || !right || sign(before)), closes: right && (c !== '_' || !left || sign(after)),
      }
      if (c === '~' && size > 2) run.opens = run.closes = false
      runs.push(run)
      if (last) last.next = run
      last = run
      i += size
    } else if (c === '[' || (c === '!' && s[i + 1] === '[')) {
      const picture = c === '!'
      brackets.push({ part: add({ text: picture ? '![' : '[' }), run: last, picture })
      i += picture ? 2 : 1
    } else if (c === ']' && brackets.length) {
      const open = brackets.pop()!, address = s[i + 1] === '(' ? addressAt(s, i + 1) : undefined
      if (!address) {
        if (s[i + 1] === '(' && (wasted += Math.min(s.length - i, 5000)) > 500000) refuse(n, 'It has too many links that never end.')
        text.push(c)
        i++
        continue
      }
      if (open.picture) refuse(n, 'A picture has a line of its own, with an empty line above and below.')
      if (address.title) refuse(n, "A link can't have a title. Put it in the text.")
      if (/^ ?\{ *button[ }]/.test(s.slice(address.end, address.end + 12))) refuse(n, 'A button has a line of its own.')
      flush()
      parts[open.part].text = ''
      links.set(open.part + 1, address.href)
      linkEnds.add(parts.length)
      if (open.part + 1 === parts.length) refuse(n, 'This link has no text.')
      pairUp(open.run)
      brackets = [] // no link inside a link
      i = address.end
    } else {
      // plain text, up to the next sign that may mean something
      let to = i + 1
      while (to < s.length && !'\\\n`<*_~[!]'.includes(s[to])) to++
      let end = to
      if (s[to] === '\n') while (end > i && s[end - 1] === ' ') end--
      spaces = to - end
      text.push(s.slice(i, end))
      i = to
    }
  }
  flush()
  pairUp(undefined)
  for (const r of runs) if (r.left < r.size) parts[r.part].text = r.c.repeat(r.left)

  const out: Node[] = [], on: Record<Style, number> = { bold: 0, italic: 0, strike: 0 }
  let href: string | undefined, before = '', beforeHref: string | undefined
  parts.forEach((part, k) => {
    for (const style of styles) on[style] += changes[style].get(k) ?? 0
    if (linkEnds.has(k)) href = undefined
    if (links.has(k)) href = links.get(k)
    if (!part.br && !part.text) return
    if (out.length >= maxNodes) refuse(n, 'It has too many parts.')
    if (part.br) return (before = '', void out.push({ type: 'hardBreak' }))
    const key = `${styles.filter((style) => on[style] > 0)} ${!!part.code}`, previous: any = out[out.length - 1]
    if (previous && before === key && beforeHref === href) return void (previous.text += part.text)
    const marks: Mark[] = [
      ...(href === undefined ? [] : [{ type: 'link', attrs: { href } } as Mark]),
      ...styles.filter((style) => on[style] > 0).map((type): Mark => ({ type })),
      ...(part.code ? [{ type: 'code' } as Mark] : []),
    ]
    out.push({ type: 'text', text: part.text, ...(marks.length && { marks }) })
    before = key
    beforeHref = href
  })
  return out
}

// ---- what counts as the same ----

type Piece = { text: string; marks: string[]; href?: string }

/**
 * The lines of a text block, as pieces with their formatting. A browser shows one space for a tab or a line's end in the
 * text and none at a line's edge, so they go, and a space between two pieces has the formatting both have.
 */
function piecesOf(nodes: any[]): Piece[][] {
  const lines: Piece[][] = [[]]
  for (const n of nodes) {
    if (n?.type === 'hardBreak') { lines.push([]); continue }
    const marks: any[] = n?.marks ?? [], code = marks.some((m) => m?.type === 'code')
    const piece = { marks: [...new Set(marks.map((m) => String(m?.type)))].filter((m) => m !== 'link').sort(), href: marks.find((m) => m?.type === 'link')?.attrs?.href }
    const text: string = code ? n.text : String(n?.text ?? '').replace(/[\t\n\r]+/g, ' ')
    const line = lines[lines.length - 1]
    if (code) { if (text) line.push({ ...piece, text }); continue }
    const inner = text.replace(/^ +/, ''), start = text.length - inner.length, end = lastSign(inner)
    if (start) line.push({ marks: [], text: ' '.repeat(start) })
    if (end) line.push({ ...piece, text: inner.slice(0, end) })
    if (inner.length > end) line.push({ marks: [], text: ' '.repeat(inner.length - end) })
  }
  const blank = (p: Piece) => !p.marks.includes('code') && lastSign(p.text) === 0
  const done = lines.map((line) => {
    const out: Piece[] = [], blanks = line.map(blank)
    // the first piece after each that isn't only spaces
    const following: (Piece | undefined)[] = []
    for (let i = line.length - 1, next: Piece | undefined; i >= 0; i--) {
      following[i] = next
      if (!blanks[i]) next = line[i]
    }
    let before: Piece | undefined
    line.forEach((p, i) => {
      if (!blanks[i]) before = p
      else {
        const after = following[i]
        if (!before || !after) return
        p = { text: p.text, marks: before.marks.filter((m) => m !== 'code' && after.marks.includes(m)), ...(before.href === after.href && { href: before.href }) }
      }
      const last = out[out.length - 1]
      if (last && last.href === p.href && last.marks.join() === p.marks.join()) last.text += p.text
      else out.push({ ...p })
    })
    return out
  })
  while (done.length > 1 && !done[done.length - 1].length) done.pop()
  return done
}

/** The length of a text without the spaces at its end. */
function lastSign(s: string): number {
  let end = s.length
  while (end && s[end - 1] === ' ') end--
  return end
}

const defaults: Record<string, Attrs> = {
  paragraph: { align: 'left' }, heading: { align: 'left' }, orderedList: { start: 1, type: null }, codeBlock: { language: '' },
  image: { alt: '', caption: '', size: 'normal' }, button: { look: 'primary', align: 'left' }, callout: { tone: 'info' },
  section: { background: 'plain', width: 'text' }, latestPosts: { count: 3 },
}

function attrsOf(n: any): Attrs {
  const usual = defaults[n.type] ?? {}, out: Attrs = {}
  for (const key of Object.keys(n.attrs ?? {}).sort()) if (n.attrs[key] != null && n.attrs[key] !== usual[key]) out[key] = n.attrs[key]
  return out
}

/** A block without what makes no difference. */
function canon(n: any): any {
  if (n?.type === 'paragraph' || n?.type === 'heading') return [n.type, attrsOf(n), piecesOf(n.content ?? []).map((line) => line.map((p) => [p.text, p.marks, p.href]))]
  if (n?.type === 'codeBlock') return [n.type, attrsOf(n), (n.content ?? []).map((t: any) => t?.text).join('')]
  if (!Object.hasOwn(defaults, n?.type) && !['bulletList', 'listItem', 'blockquote', 'horizontalRule', 'columns', 'column'].includes(n?.type)) return n
  return [n.type, attrsOf(n), canonAll(n.content)]
}

/** A paragraph or heading with nothing in it, which the site leaves out. */
const isEmpty = (n: any): boolean => (n?.type === 'paragraph' || n?.type === 'heading') && !(n.content ?? []).some((c: any) =>
  c?.type === 'hardBreak' || ((c?.marks ?? []).some((m: any) => m?.type === 'code') ? !!c.text : /[^ \t\n\r]/.test(c?.text ?? '')))
const canonAll = (nodes: any): any[] => (nodes ?? []).filter((n: any) => !isEmpty(n)).map(canon)

function means(text: string, nodes: any[]): boolean {
  try {
    return JSON.stringify(canonAll(read(text))) === JSON.stringify(canonAll(nodes))
  } catch (e) {
    if (e instanceof Refused) return false
    throw e
  }
}

// ---- writing ----

const asJson = (n: any): string => '::block ' + JSON.stringify(n)

/** The first of these ways to write a block that reads back as the same block. */
function safest(n: any, ...ways: (() => string)[]): string {
  let last = ''
  for (const way of ways) {
    const text = way()
    if (text === last) continue
    last = text
    if (means(text, [n])) return text
  }
  return asJson(n)
}

/** Blocks with an empty line between them; in a list's item, a list goes right under the text it belongs to. */
function writeAll(nodes: any[], check = false, item = false): string {
  let out = ''
  let before = '', other = false
  for (const n of nodes ?? []) {
    if (isEmpty(n)) continue
    // two lists in a row would be read as one, so the second has another marker
    other = n.type === before && !other
    const under = item && before === 'paragraph' && (n.type === 'bulletList' || (n.type === 'orderedList' && (n.attrs?.start ?? 1) === 1))
    before = n.type
    out += (out && (under ? '\n' : '\n\n')) + (check && !careful.includes(n.type) ? safest(n, () => write(n, other)) : write(n, other))
  }
  return out
}

/** The blocks write itself reads back. */
const careful = ['paragraph', 'heading', 'image', 'button']

function write(n: any, other: boolean): string {
  const attrs = n?.attrs ?? {}
  switch (n?.type) {
    case 'paragraph': {
      const end = attrs.align && attrs.align !== 'left' ? ` {align=${attrs.align}}` : ''
      return safest(n, () => lineText(n, '*') + end, () => lineText(n, '_') + end)
    }
    case 'heading': {
      const end = attrs.align && attrs.align !== 'left' ? ` {align=${attrs.align}}` : '', start = '#'.repeat(attrs.level) + ' '
      const text = (italic: string) => start + lineText(n, italic).replace(/#$/, '\\#') + end
      return safest(n, () => text('*'), () => text('_'))
    }
    case 'bulletList':
      return (n.content ?? []).map((item: any) => hang(other ? '* ' : '- ', writeAll(item?.content, false, true))).join('\n')
    case 'orderedList':
      return (n.content ?? []).map((item: any, i: number) => hang(`${(attrs.start ?? 1) + i}${other ? ')' : '.'} `, writeAll(item?.content, false, true))).join('\n')
    case 'blockquote':
      return writeAll(n.content).split('\n').map((line) => (line ? '> ' + line : '>')).join('\n')
    case 'codeBlock': {
      const code = (n.content ?? []).map((t: any) => t?.text ?? '').join('')
      let fence = '```'
      for (const m of code.matchAll(/`{3,}/g)) if (m[0].length >= fence.length) fence = '`'.repeat(m[0].length + 1)
      return `${fence}${attrs.language ?? ''}\n${code && code + '\n'}${fence}`
    }
    case 'horizontalRule':
      return '---'
    case 'image':
      return safest(n, () => `![${label(attrs.alt)}](${attrs.src}${attrs.caption ? ` "${attrs.caption.replace(/["\\]/g, '\\$&')}"` : ''})` + settings({ size: attrs.size }, 'image'))
    case 'button':
      return safest(n, () => `[${label(attrs.label)}](${address(attrs.href)}){button${settings({ look: attrs.look, align: attrs.align }, 'button').replace(/^\{/, ' ') || '}'}`)
    case 'callout':
      return hold(attrs.tone ?? 'info', n)
    case 'section':
      return hold('section' + settings({ background: attrs.background, width: attrs.width }, 'section'), n)
    case 'columns':
    case 'column':
      return hold(n.type, n)
    case 'latestPosts':
      return `::latest-posts{count=${attrs.count ?? 3}}`
    default:
      return asJson(n)
  }
}

const hold = (name: string, n: any): string => {
  const inner = writeAll(n.content)
  return `:::${name}\n${inner && inner + '\n'}:::`
}

/** An item's text after its marker, the lines below it indented as far. */
const hang = (marker: string, text: string): string =>
  (marker + text.split('\n').map((line, i) => (i && line ? ' '.repeat(marker.length) + line : line)).join('\n')).trimEnd()

function settings(attrs: Attrs, type: string): string {
  const set = Object.entries(attrs).filter(([key, value]) => value != null && value !== defaults[type][key])
  return set.length ? `{${set.map(([key, value]) => `${key}=${value}`).join(' ')}}` : ''
}

const label = (s: any): string => String(s ?? '').replace(/[\\[\]]/g, '\\$&')
const address = (href: any): string => (/[()<>]/.test(href) ? `<${href}>` : String(href))

/** Text with a \ before each sign that would mean something. */
const escaped = (s: string): string =>
  s.replace(/[\\`*[\]]|~~+|<(?=[a-z/!?])|\{(?=align=|size=| *button)|!$/gi, (c) => c.replace(/./g, '\\$&'))
    .replace(/_/g, (c, at, all) => (/[a-z0-9]/i.test(all[at - 1] ?? '') && /[a-z0-9]/i.test(all[at + 1] ?? '') ? c : '\\_'))

function codeText(s: string): string {
  let size = 1
  const runs = new Set([...s.matchAll(/`+/g)].map((m) => m[0].length))
  while (runs.has(size)) size++
  const pad = /^`|`$|^ .* $/s.test(s) ? ' ' : ''
  return '`'.repeat(size) + pad + s + pad + '`'.repeat(size)
}

/** The text of a paragraph or heading. */
function lineText(n: any, italic: string): string {
  const sign: Record<string, string> = { bold: '**', italic, strike: '~~' }
  return piecesOf(n.content ?? []).map((line) => {
    const wants = line.map((p) => [...(p.href === undefined ? [] : ['link:' + p.href]), ...['bold', 'italic', 'strike'].filter((m) => p.marks.includes(m))])
    // how many pieces from here on have this formatting: the longest is opened first, so it closes last
    const lasts = (mark: string, from: number) => {
      let k = from
      while (k < wants.length && k - from < 100 && wants[k].includes(mark)) k++
      return k
    }
    let out = '', open: string[] = []
    const close = (keep: number) => {
      while (open.length > keep) {
        const mark = open.pop()!
        out += mark.startsWith('link:') ? `](${address(mark.slice(5))})` : sign[mark]
      }
    }
    line.forEach((p, i) => {
      let keep = 0
      while (keep < open.length && wants[i].includes(open[keep])) keep++
      close(keep)
      for (const mark of wants[i].filter((m) => !open.includes(m)).map((m) => ({ m, end: lasts(m, i) })).sort((a, b) => b.end - a.end).map(({ m }) => m)) {
        out += mark.startsWith('link:') ? '[' : sign[mark]
        open.push(mark)
      }
      out += p.marks.includes('code') ? codeText(p.text) : escaped(p.text)
    })
    close(0)
    // what would start another block at the start of a line
    return out.replace(/^(?:#{1,6}(?= |$)|>|[-+](?= |$)|::|=+$|-+$|[|:-][-|: ]*$)/, '\\$&').replace(/^(\d{1,9})(?=[.)](?: |$))/, '$1\\')
  }).join('\\\n')
}
