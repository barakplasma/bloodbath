// The blocks and formatting of a body (pb_hooks/pocketpress/document.ts), as the editor draws them.
import { Extension, Mark, Node } from '@tiptap/core'
import Blockquote from '@tiptap/extension-blockquote'
import Bold from '@tiptap/extension-bold'
import Code from '@tiptap/extension-code'
import CodeBlock from '@tiptap/extension-code-block'
import HardBreak from '@tiptap/extension-hard-break'
import Heading from '@tiptap/extension-heading'
import HorizontalRule from '@tiptap/extension-horizontal-rule'
import Italic from '@tiptap/extension-italic'
import Link from '@tiptap/extension-link'
import { BulletList, ListItem, ListKeymap, OrderedList } from '@tiptap/extension-list'
import Paragraph from '@tiptap/extension-paragraph'
import Strike from '@tiptap/extension-strike'
import { Dropcursor, Gapcursor, Placeholder, UndoRedo } from '@tiptap/extensions'
import { ImagePlus } from 'lucide'
import { imageAddress, linkAddress } from './contract.js'
import { el, icon } from './dom.js'
import { source } from './upload.js'

/** An attribute kept as data-<name>, one of a few values. */
const choice = (name, values, fallback = null) => ({
  default: fallback,
  parseHTML: (e) => (values.includes(e.getAttribute('data-' + name)) ? e.getAttribute('data-' + name) : fallback),
  renderHTML: (attrs) => (attrs[name] ? { ['data-' + name]: attrs[name] } : {}),
})
const words = (name, max, from = 'data-' + name) => ({
  default: '',
  parseHTML: (e) => (e.getAttribute(from) ?? '').slice(0, max),
  renderHTML: (attrs) => (attrs[name] ? { [from]: attrs[name] } : {}),
})
const aligns = ['left', 'center', 'right']

/** The address of one of the site's own pictures, also when it was copied from the site with its host. */
export function ownImage(src) {
  try {
    const url = new URL(src, location.href)
    return url.origin === location.origin ? imageAddress(url.pathname) : ''
  } catch {
    return ''
  }
}

/** A block of ours: <div data-press="name">, so that copying and pasting keeps it. */
const block = (name, spec) =>
  Node.create({
    name,
    group: 'block',
    parseHTML: () => [{ tag: `div[data-press="${name}"]` }],
    renderHTML: ({ HTMLAttributes }) => ['div', { 'data-press': name, ...HTMLAttributes }, ...(spec.content ? [0] : [])],
    ...spec,
  })

const Section = block('section', {
  content: 'block+',
  defining: true,
  isolating: true, // Enter twice makes a paragraph in it, not a second section
  addAttributes: () => ({ background: choice('background', ['plain', 'tint', 'accent', 'dark'], 'plain'), width: choice('width', ['text', 'wide'], 'text') }),
  renderHTML: ({ HTMLAttributes }) => ['div', { 'data-press': 'section', ...HTMLAttributes }, ['div', { class: 'press-inside' }, 0]],
})
const Columns = block('columns', { content: 'column{2,4}', defining: true, isolating: true })
const Column = block('column', { group: '', content: 'block+', defining: true, isolating: true })
const Callout = block('callout', { content: 'block+', defining: true, addAttributes: () => ({ tone: choice('tone', ['info', 'tip', 'warning'], 'info') }) })

/** A block with nothing to type in. draw makes its content again when an attribute changes. */
const drawn = (name, draw) => () => ({ node, editor, getPos }) => {
  const dom = el('div', { 'data-press': name })
  const show = () => {
    for (const [key, value] of Object.entries(node.attrs)) if (['size', 'align', 'look'].includes(key)) dom.setAttribute('data-' + key, value ?? '')
    dom.replaceChildren(...[draw(node.attrs, editor, getPos)].flat())
  }
  show()
  return {
    dom,
    update(next) {
      if (next.type !== node.type) return false
      const same = Object.entries(next.attrs).every(([key, value]) => value === node.attrs[key])
      node = next
      if (!same) show()
      return true
    },
    ignoreMutation: () => true,
    stopEvent: (e) => !!e.target.closest?.('button'),
  }
}

const Image = block('image', {
  atom: true,
  draggable: true,
  addAttributes: () => ({
    src: { default: '', parseHTML: (e) => ownImage((e.matches('img') ? e : e.querySelector('img'))?.getAttribute('src') ?? ''), rendered: false },
    alt: { default: '', parseHTML: (e) => ((e.matches('img') ? e : e.querySelector('img'))?.getAttribute('alt') ?? '').slice(0, 300), rendered: false },
    caption: words('caption', 300),
    size: choice('size', ['normal', 'wide', 'full'], 'normal'),
  }),
  parseHTML: () => [
    { tag: 'div[data-press="image"]', getAttrs: (e) => (ownImage(e.querySelector('img')?.getAttribute('src') ?? '') ? null : false) },
    { tag: 'img[src]', getAttrs: (e) => (ownImage(e.getAttribute('src')) ? null : false) },
  ],
  renderHTML: ({ node, HTMLAttributes }) => ['div', { 'data-press': 'image', ...HTMLAttributes }, ['img', { src: node.attrs.src, alt: node.attrs.alt }]],
  addNodeView: drawn('image', ({ src, alt, caption }) => [el('img', { src, alt, draggable: 'false' }), caption ? el('p', { class: 'press-caption' }, caption) : []].flat()),
})

/** Where a picture goes in a ready-made layout. It's only in the editor: nothing is saved until one is chosen. */
const PictureSpot = block('pictureSpot', {
  atom: true,
  addNodeView: drawn('pictureSpot', (_, editor, getPos) =>
    el('button', { type: 'button', onclick: () => editor.storage.press.choosePicture(getPos()) }, icon(ImagePlus), 'Choose a picture')),
})

const Button = block('button', {
  atom: true,
  draggable: true,
  addAttributes: () => ({
    label: words('label', 80),
    href: { ...words('href', 2000), parseHTML: (e) => linkAddress(e.getAttribute('data-href')) || '/' },
    look: choice('look', ['primary', 'secondary'], 'primary'),
    align: choice('align', aligns, 'left'),
  }),
  addNodeView: drawn('button', ({ label }) => el('span', { class: 'press-button' }, label || 'Button')),
})

const pictures = new Map()
/** The posts a visitor would see now, fetched once. */
const latest = () => {
  if (!pictures.has('posts')) pictures.set('posts', source.latest().catch(() => ({ items: [] })))
  return pictures.get('posts')
}
const LatestPosts = block('latestPosts', {
  atom: true,
  draggable: true,
  addAttributes: () => ({
    count: { default: 3, parseHTML: (e) => Math.min(12, Math.max(1, Math.trunc(e.getAttribute('data-count')) || 3)), renderHTML: (a) => ({ 'data-count': a.count }) },
  }),
  addNodeView: drawn('latestPosts', ({ count }) => {
    const grid = el('div', { class: 'press-posts' })
    latest().then(({ items }) => {
      grid.append(...items.slice(0, count ?? 3).map((p) => el('div', { class: 'press-post' }, p.cover && el('img', { src: p.cover, alt: '' }), el('strong', {}, p.title), el('span', {}, p.excerpt))))
      if (!items.length) grid.append(el('div', { class: 'press-post' }, el('strong', {}, 'Latest posts'), el('span', {}, 'Published posts are listed here.')))
    })
    return grid
  }),
})

// What isn't known, kept as it was (body.js)
const json = { json: { default: 'null', parseHTML: (e) => e.getAttribute('data-json') ?? 'null', renderHTML: (a) => ({ 'data-json': a.json }) } }
const typeOf = (text) => String(JSON.parse(text)?.type ?? 'unknown').slice(0, 60)
const UnknownBlock = block('unknownBlock', {
  atom: true,
  addAttributes: () => json,
  addNodeView: drawn('unknownBlock', (a) => [el('strong', {}, typeOf(a.json)), ' This editor can\'t show this block. It\'s kept as it is.']),
})
const UnknownText = Node.create({
  name: 'unknownText',
  group: 'inline',
  inline: true,
  atom: true,
  addAttributes: () => json,
  parseHTML: () => [{ tag: 'span[data-press="unknownText"]' }],
  renderHTML: ({ node, HTMLAttributes }) => ['span', { 'data-press': 'unknownText', title: "This editor can't show this. It's kept as it is.", ...HTMLAttributes }, typeOf(node.attrs.json)],
})
const UnknownMark = Mark.create({
  name: 'unknownMark',
  excludes: '',
  inclusive: false,
  addAttributes: () => json,
  parseHTML: () => [{ tag: 'span[data-press="unknownMark"]' }],
  renderHTML: ({ HTMLAttributes }) => ['span', { 'data-press': 'unknownMark', ...HTMLAttributes }, 0],
})

const Alignment = Extension.create({
  name: 'alignment',
  addGlobalAttributes: () => [{ types: ['paragraph', 'heading'], attributes: { align: choice('align', aligns) } }],
})

export const extensions = ({ placeholder }) => [
  Node.create({ name: 'doc', topNode: true, content: 'block+' }),
  Node.create({ name: 'text', group: 'inline' }),
  Paragraph,
  Heading.extend({
    parseHTML: () => [1, 2, 3, 4, 5, 6].map((n) => ({ tag: 'h' + n, attrs: { level: Math.min(4, Math.max(2, n)) } })),
  }).configure({ levels: [2, 3, 4] }),
  BulletList,
  OrderedList,
  ListItem.extend({ content: 'block+' }),
  ListKeymap,
  Blockquote,
  CodeBlock.configure({ enableTabIndentation: true, tabSize: 2 }),
  HorizontalRule,
  HardBreak,
  Bold,
  Italic,
  Strike,
  Code.extend({ excludes: '' }), // code can be a link, or bold
  Link.extend({ addAttributes: () => ({ href: { default: null } }) }).configure({
    openOnClick: false,
    defaultProtocol: 'https',
    HTMLAttributes: { target: null, rel: null },
    isAllowedUri: (url) => linkAddress(url) !== '',
  }),
  Alignment, Section, Columns, Column, Callout, Image, PictureSpot, Button, LatestPosts, UnknownBlock, UnknownText, UnknownMark,
  UndoRedo,
  Gapcursor,
  Dropcursor.configure({ color: false, class: 'press-drop', width: 3 }),
  Placeholder.configure({ includeChildren: true, placeholder }),
]
