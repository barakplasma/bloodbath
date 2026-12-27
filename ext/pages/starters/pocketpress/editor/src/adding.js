// What can be added: the "Add block" menu, the same list where "/" is typed, and the ready-made layouts.
import { Columns2, Columns3, GalleryVertical, Heading2, Heading3, Image as Picture, Info, LayoutTemplate, List, ListOrdered, Megaphone, Minus, Newspaper, PanelTop, PanelsTopLeft, Quote, RectangleHorizontal, SquareCode, Type } from 'lucide'
import { insert, path } from './blocks.js'
import { el, icon, id } from './dom.js'
import { choosePicture } from './pictures.js'

const text = (t) => (t ? [{ type: 'text', text: t }] : [])
const p = (t, align) => ({ type: 'paragraph', ...(align && { attrs: { align } }), content: text(t) })
const h = (level, t, align) => ({ type: 'heading', attrs: { level, ...(align && { align }) }, content: text(t) })
const link = (label, align = 'left') => ({ type: 'button', attrs: { label, href: '/blog', look: 'primary', align } })
const section = (background, width, ...content) => ({ type: 'section', attrs: { background, width }, content })
const columns = (...of) => ({ type: 'columns', content: of.map((content) => ({ type: 'column', content })) })

/** Text blocks change the empty paragraph the cursor is in, or a new one after the block. */
const turn = (act) => (editor) => {
  const all = path(editor.state), at = all.at(-1)
  if (at?.node.type.name !== 'paragraph' || at.node.content.size) insert(editor.view, [p()])
  act(editor.chain().focus()).run()
}
const add = (...blocks) => (editor) => insert(editor.view, blocks)

const list = [
  { group: 'Text', name: 'Text', icon: Type, words: 'paragraph', run: turn((c) => c.setParagraph()) },
  { group: 'Text', name: 'Heading', icon: Heading2, words: 'h2 title', run: turn((c) => c.setHeading({ level: 2 })) },
  { group: 'Text', name: 'Subheading', icon: Heading3, words: 'h3', run: turn((c) => c.setHeading({ level: 3 })) },
  { group: 'Text', name: 'List', icon: List, words: 'bullets', run: turn((c) => c.toggleBulletList()) },
  { group: 'Text', name: 'Numbered list', icon: ListOrdered, words: 'ordered', run: turn((c) => c.toggleOrderedList()) },
  { group: 'Text', name: 'Quote', icon: Quote, words: 'blockquote', run: turn((c) => c.toggleBlockquote()) },
  { group: 'Text', name: 'Code', icon: SquareCode, words: 'pre', run: turn((c) => c.setCodeBlock()) },
  { group: 'Text', name: 'Divider', icon: Minus, words: 'line rule hr', run: add({ type: 'horizontalRule' }) },
  { group: 'Text', name: 'Picture', icon: Picture, words: 'image photo', async run(editor) {
    const picture = await choosePicture()
    if (picture) insert(editor.view, [{ type: 'image', attrs: picture }])
    else editor.view.focus()
  } },
  { group: 'Layout', page: true, name: 'Section', icon: RectangleHorizontal, words: 'background band', run: add(section('tint', 'text', p())) },
  { group: 'Layout', page: true, name: 'Two columns', icon: Columns2, words: 'row', run: add(columns([p()], [p()])) },
  { group: 'Layout', page: true, name: 'Three columns', icon: Columns3, words: 'row', run: add(columns([p()], [p()], [p()])) },
  { group: 'Layout', page: true, name: 'Button', icon: PanelTop, words: 'link', run: add(link('Read more')) },
  { group: 'Layout', page: true, name: 'Callout', icon: Info, words: 'note tip warning', run: add({ type: 'callout', attrs: { tone: 'info' }, content: [p()] }) },
  { group: 'Layout', page: true, name: 'Latest posts', icon: Newspaper, words: 'blog', run: add({ type: 'latestPosts', attrs: { count: 3 } }) },
  { group: 'Ready-made', page: true, name: 'Hero', icon: PanelsTopLeft, words: 'header intro', run: add(
    section('accent', 'wide', h(2, 'What this site is about', 'center'), p('One or two sentences for someone who is here for the first time.', 'center'), link('Read the blog', 'center'))) },
  { group: 'Ready-made', page: true, name: 'Three features', icon: GalleryVertical, words: 'columns', run: add(
    section('plain', 'wide', h(2, 'What you get', 'center'), columns(...['First', 'Second', 'Third'].map((n) => [h(3, `${n} feature`), p('What it does, in a sentence or two.')])))) },
  { group: 'Ready-made', page: true, name: 'Picture beside text', icon: LayoutTemplate, words: 'image columns', run: add(
    section('plain', 'wide', columns([{ type: 'pictureSpot' }], [h(2, 'A heading'), p('Text that goes with the picture.'), link('Read more')]))) },
  { group: 'Ready-made', page: true, name: 'Call to action', icon: Megaphone, words: 'cta button', run: add(
    section('tint', 'text', h(2, 'What to do next', 'center'), p('Why, in one sentence.', 'center'), link('Get started', 'center'))) },
]

/** The list to pick from. owner is the element that has the focus while it's open. */
export function menu(editor, mode, { onpick, label, owner }) {
  const all = list.filter((i) => mode === 'page' || !i.page)
  const box = el('div', { class: 'press-menu', role: 'listbox', 'aria-label': label, id: id(), hidden: true })
  let shown = [], at = 0
  const mark = (n) => {
    at = n
    shown.forEach(({ row }, i) => row.setAttribute('aria-selected', String(i === at)))
    const { row } = shown[at] ?? {}
    row?.scrollIntoView({ block: 'nearest' })
    owner()?.[row ? 'setAttribute' : 'removeAttribute']('aria-activedescendant', row?.id)
  }
  return {
    box,
    /** Shows what matches what was typed. The answer is whether anything does. */
    show(query = '') {
      const q = query.toLowerCase()
      let group
      shown = all.filter((i) => !q || i.name.toLowerCase().includes(q) || i.words.split(' ').some((w) => w.startsWith(q))).map((item) => ({ item }))
      box.replaceChildren(...shown.flatMap((s, n) => {
        s.row = el('div', { role: 'option', id: id(), 'aria-selected': 'false', onmousedown: (e) => e.preventDefault(), onclick: () => onpick(s.item), onmousemove: () => at !== n && mark(n) }, icon(s.item.icon), s.item.name)
        const head = s.item.group !== group && el('div', { class: 'press-menu-group', role: 'presentation' }, (group = s.item.group))
        return head ? [head, s.row] : [s.row]
      }))
      box.hidden = !shown.length
      mark(0)
      return shown.length > 0
    },
    hide() {
      box.hidden = true
      owner()?.removeAttribute('aria-activedescendant')
    },
    /** Arrow keys and Enter, wherever they're pressed. */
    key(e) {
      if (box.hidden) return false
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') mark((at + (e.key === 'ArrowDown' ? 1 : shown.length - 1)) % shown.length)
      else if (e.key === 'Enter' || (e.key === 'Tab' && !e.shiftKey)) onpick(shown[at].item)
      else return false
      e.preventDefault()
      return true
    },
  }
}
