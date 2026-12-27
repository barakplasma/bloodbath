// The editor. It takes the place of a <textarea data-press-editor="post|page">, which keeps the body as JSON and tells the
// form about changes with an input event.
import { Editor, Extension } from '@tiptap/core'
import { NodeSelection, Plugin } from '@tiptap/pm/state'
import { AlignCenter, AlignLeft, AlignRight, ArrowDown, ArrowLeft, ArrowRight, ArrowUp, Bold, Code, Columns3, Copy, ImagePlus, Italic, Link as LinkIcon, List, ListOrdered, Minus, Plus, Quote, Redo2, SquareCode, Strikethrough, Trash2, Undo2, Unlink, X } from 'lucide'
import { menu } from './adding.js'
import { Picked, addAtEnd, addColumn, canDuplicate, canMove, change, duplicate, insert, move, names, pick, picked, remove } from './blocks.js'
import { load, save } from './body.js'
import { linkAddress, maxBody, problem } from './contract.js'
import { apart, button, el, icon, id, labelled, onEnter, select } from './dom.js'
import { Paste, uploading } from './paste.js'
import { choosePicture } from './pictures.js'
import { extensions } from './schema.js'

const mac = /Mac|iP/.test(navigator.platform)
const keys = (k) => (mac ? k.replace('Mod+', '⌘').replace('Alt+', '⌥').replace('Shift+', '⇧') : k.replace('Mod', 'Ctrl'))

/** The address someone meant: "example.com" is https, and an email address is mailto. '' when it can't be a link. */
function meant(typed) {
  const t = typed.trim()
  if (/^[^\s@/:]+@[^\s@/]+\.[^\s@/]+$/.test(t)) return linkAddress('mailto:' + t)
  if (/^[\w-]+(\.[\w-]+)+([/?#]|$)/.test(t)) return linkAddress('https://' + t)
  return linkAddress(t)
}
const badLink = 'Use an address such as https://example.com, /about, #part, mailto: or tel:'

/** Puts the editor in the textarea's place. The answer takes it away again. */
export function mount(area) {
  const gone = new AbortController(), { signal } = gone
  const mode = area.dataset.pressEditor === 'page' ? 'page' : 'post'
  const label = area.labels?.[0]?.textContent.trim() || area.getAttribute('aria-label') || 'Text'
  const start = load(area.value)
  if (!start) return unreadable(area)

  const root = apart(el('div', { class: 'press-editor', 'data-mode': mode }))
  const tools = el('div', { class: 'press-tools', role: 'toolbar', 'aria-label': 'Formatting' })
  const top = el('div', { class: 'press-top' }, tools)
  const said = el('div', { class: 'press-said', hidden: true })
  const canvas = el('div', { class: 'press-canvas' })
  const wrong = el('p', { role: 'alert', hidden: true })
  const say = (text) => {
    said.hidden = !text
    said.replaceChildren(...(text ? [el('p', { role: 'alert' }, text, button('Close this message', X, () => say(''), { class: 'press-plain' }))] : []))
  }

  let editor, checking
  let quiet = false, typing = false // the bar would be in the way of someone who's typing
  const slash = { from: null, off: null }

  const Keys = Extension.create({
    name: 'press',
    priority: 1500,
    addStorage: () => ({ choosePicture: fillSpot }), // for the place of a picture (schema.js)
    addKeyboardShortcuts: () => ({
      'Mod-k': () => (openLink(), true),
      'Alt-Shift-ArrowUp': () => step(-1),
      'Alt-Shift-ArrowDown': () => step(1),
      'Alt-F10': () => (tools.querySelector('[tabindex="0"]').focus(), true),
    }),
    addProseMirrorPlugins: () => [
      new Plugin({ props: {
        handleKeyDown: (_, e) => typed.key(e) || (e.key === 'Escape' && slash.from != null && (closeSlash(), e.preventDefault(), true)),
        // Typing or pasting with a picture or another whole block selected goes on under it, and doesn't replace it
        handleTextInput(view, _from, _to, text) {
          if (!below(view)) return false
          view.dispatch(view.state.tr.insertText(text))
          return true
        },
        handlePaste: (view) => (below(view), false),
      } }),
    ],
  })

  function below(view) {
    const { selection } = view.state
    if (!(selection instanceof NodeSelection) || !selection.node.isBlock) return false
    insert(view, [{ type: 'paragraph' }])
    return true
  }

  function step(dir) {
    const { block } = picked(editor.state)
    return block ? move(editor.view, block.pos, dir) || true : false
  }

  async function fillSpot(pos) {
    const picture = await choosePicture()
    const { state, view } = editor
    if (!picture || state.doc.nodeAt(pos)?.type.name !== 'pictureSpot') return
    const tr = state.tr.replaceWith(pos, pos + 1, state.schema.nodes.image.create(picture))
    view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, pos)))
    view.focus()
  }

  editor = new Editor({
    element: canvas,
    injectCSS: false,
    content: start,
    extensions: [
      ...extensions({ placeholder: ({ node, editor: e, pos }) => (node.type.name === 'heading' ? 'Heading' : node.type.name === 'paragraph' ? (pos === 0 && e.isEmpty ? 'Write here, or type / to add a block' : 'Type / to add a block') : '') }),
      Picked,
      Keys,
      Paste.configure({ mode, said: say }),
    ],
    editorProps: { scrollThreshold: { top: 100, bottom: 80, left: 0, right: 0 }, scrollMargin: { top: 110, bottom: 90, left: 0, right: 0 }, attributes: { class: 'press-doc', role: 'textbox', 'aria-multiline': 'true', 'aria-label': label } },
    onUpdate() {
      const body = save(editor.getJSON())
      area.value = JSON.stringify(body)
      area.dispatchEvent(new Event('input', { bubbles: true }))
      clearTimeout(checking)
      checking = setTimeout(() => check(body), 400)
    },
    onTransaction: ({ transaction }) => {
      if (transaction.docChanged) quiet = typing
      else if (transaction.selectionSet) quiet = false
      typing = false
      requestAnimationFrame(refresh)
    },
    onFocus: () => requestAnimationFrame(refresh),
  })

  function check(body) {
    const text = problem(body) || (new Blob([area.value]).size > maxBody ? "It's too long to save. Split it in two." : '')
    wrong.hidden = !text
    wrong.textContent = text && `This can't be saved as it is. ${text}`
  }

  // --- The toolbar

  const run = (act) => () => { act(editor.chain().focus()).run() }
  const tool = (name, shapes, act, on, can) => {
    const b = button(name, shapes, act, { onmousedown: (e) => e.preventDefault(), ...(on && { 'aria-pressed': 'false' }) })
    states.push(() => {
      if (on) b.setAttribute('aria-pressed', String(on()))
      if (can) b.disabled = !can()
    })
    return b
  }
  const states = []
  const is = (...a) => () => editor.isActive(...a)
  const styles = select([['0', 'Text'], ['2', 'Heading'], ['3', 'Subheading'], ['4', 'Small heading']], '0', (v) => run((c) => (v === '0' ? c.setParagraph() : c.setHeading({ level: Number(v) })))(), { 'aria-label': 'Text style' })
  states.push(() => {
    styles.value = String(editor.getAttributes('heading').level ?? 0)
    styles.disabled = !editor.isActive('paragraph') && !editor.isActive('heading')
  })
  const aligned = () => editor.getAttributes('heading').align ?? editor.getAttributes('paragraph').align ?? 'left'
  const align = (to, shapes) => tool(`Align ${to}`, shapes, () => {
    const value = to === 'left' ? null : to
    editor.chain().focus().updateAttributes('paragraph', { align: value }).updateAttributes('heading', { align: value }).run()
  }, () => aligned() === to, () => editor.isActive('paragraph') || editor.isActive('heading'))
  const gap = () => el('span', { class: 'press-gap', 'aria-hidden': 'true' })
  const adder = el('button', { type: 'button', class: 'press-add', 'aria-haspopup': 'listbox', 'aria-expanded': 'false', onmousedown: (e) => e.preventDefault(), onclick: () => toggleAdd(adder) }, icon(Plus), el('span', {}, 'Add block'))
  const linker = tool(`Link (${keys('Mod+K')})`, LinkIcon, () => openLink(), is('link'), () => editor.state.selection.$from.parent.inlineContent && !editor.isActive('codeBlock'))

  tools.append(adder, el('div', { class: 'press-scroll' },
    styles, gap(),
    tool(`Bold (${keys('Mod+B')})`, Bold, run((c) => c.toggleBold()), is('bold'), () => editor.can().toggleBold()),
    tool(`Italic (${keys('Mod+I')})`, Italic, run((c) => c.toggleItalic()), is('italic'), () => editor.can().toggleItalic()),
    tool('Strikethrough', Strikethrough, run((c) => c.toggleStrike()), is('strike'), () => editor.can().toggleStrike()),
    tool('Code in a line', Code, run((c) => c.toggleCode()), is('code'), () => editor.can().toggleCode()),
    linker, gap(),
    tool('List', List, run((c) => c.toggleBulletList()), is('bulletList')),
    tool('Numbered list', ListOrdered, run((c) => c.toggleOrderedList()), is('orderedList')),
    tool('Quote', Quote, run((c) => c.toggleBlockquote()), is('blockquote')),
    tool('Code block', SquareCode, run((c) => c.toggleCodeBlock()), is('codeBlock')),
    tool('Divider', Minus, () => insert(editor.view, [{ type: 'horizontalRule' }])),
    tool('Picture', ImagePlus, async () => {
      const picture = await choosePicture()
      if (picture) insert(editor.view, [{ type: 'image', attrs: picture }])
      else editor.commands.focus()
    }), gap(),
    align('left', AlignLeft), align('center', AlignCenter), align('right', AlignRight), gap(),
    tool(`Undo (${keys('Mod+Z')})`, Undo2, run((c) => c.undo()), null, () => editor.can().undo()),
    tool(`Redo (${keys('Mod+Shift+Z')})`, Redo2, run((c) => c.redo()), null, () => editor.can().redo()),
  ))
  // One stop for Tab, then the arrow keys
  const stops = [...tools.querySelectorAll('button,select')]
  const stop = (to) => stops.forEach((b) => { b.tabIndex = b === to ? 0 : -1 })
  stop(adder)
  tools.addEventListener('focusin', (e) => stops.includes(e.target) && stop(e.target))
  tools.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && adding.box.hidden) return e.preventDefault(), editor.commands.focus()
    const can = stops.filter((b) => !b.disabled), i = can.indexOf(e.target)
    const to = { ArrowRight: can[(i + 1) % can.length], ArrowLeft: can.at(i - 1), Home: can[0], End: can.at(-1) }[e.key]
    if (i < 0 || !to || !adding.box.hidden) return
    e.preventDefault()
    to.focus()
  })

  // --- Adding: from the buttons, and by typing "/"

  let opener
  const adding = menu(editor, mode, { label: 'Add a block', owner: () => opener, onpick: (item) => { closeAdd(); if (opener !== adder) addAtEnd(editor.view); item.run(editor) } })
  function toggleAdd(from) {
    const was = opener === from && !adding.box.hidden
    closeAdd()
    closeSlash()
    if (was) return
    opener = from
    adding.show()
    from.setAttribute('aria-expanded', 'true')
    from.focus()
    if (from === adder) top.append(adding.box)
    else end.append(adding.box)
    adding.box.scrollIntoView({ block: 'nearest' })
  }
  function closeAdd() {
    adding.hide()
    opener?.setAttribute('aria-expanded', 'false')
  }
  const last = el('button', { type: 'button', 'aria-haspopup': 'listbox', 'aria-expanded': 'false', onclick: () => toggleAdd(last) }, icon(Plus), 'Add block')
  const end = el('div', { class: 'press-end' }, last)
  root.addEventListener('keydown', (e) => {
    if (adding.box.hidden) return
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      closeAdd()
      opener.focus()
    } else if (adding.key(e)) e.stopPropagation()
  }, true)

  const typed = menu(editor, mode, { label: 'Blocks', owner: () => editor.view.dom, onpick(item) {
    const { from } = slash, to = editor.state.selection.from
    closeSlash()
    editor.view.dispatch(editor.state.tr.delete(from, to))
    item.run(editor)
  } })
  function closeSlash() {
    slash.off = slash.from
    slash.from = null
    typed.hide()
  }
  function lookForSlash() {
    const { $from, empty } = editor.state.selection
    const before = empty && editor.isFocused && $from.parent.type.name === 'paragraph' ? $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc') : ''
    const query = before.match(/(?:^|\s)\/([\p{L}\d][\p{L}\d ]{0,20}|)$/u)?.[1]
    if (query === undefined) {
      if (slash.from != null) closeSlash()
      slash.off = null
      return
    }
    const from = $from.pos - query.length - 1
    if (slash.off === from) return // it was closed with Escape
    if (!typed.show(query)) return typed.hide()
    slash.from = from
    place(typed.box, editor.view.coordsAtPos(from))
  }

  /** Puts a small box under a place in the text, or above it when there's no room, inside the canvas. */
  function place(box, at) {
    const frame = canvas.getBoundingClientRect()
    const left = Math.max(8, Math.min(at.left - frame.left, frame.width - box.offsetWidth - 8))
    const under = at.bottom + 6 + box.offsetHeight < innerHeight || at.top - box.offsetHeight < tools.getBoundingClientRect().bottom
    box.style.left = left + 'px'
    box.style.top = (under ? at.bottom - frame.top + 6 : at.top - frame.top - box.offsetHeight - 6) + 'px'
  }

  // --- A link

  const linking = el('div', { class: 'press-link', role: 'group', 'aria-label': 'Link', hidden: true })
  function openLink() {
    if (!editor.state.selection.$from.parent.inlineContent || editor.isActive('codeBlock')) return
    if (editor.isActive('link')) editor.commands.extendMarkRange('link')
    const { from, to, empty } = editor.state.selection
    const was = editor.getAttributes('link').href ?? ''
    const address = el('input', { type: 'text', inputmode: 'url', autocomplete: 'off', spellcheck: 'false', value: was, placeholder: 'https:// or /about' })
    const text = empty && el('input', { type: 'text' })
    const no = el('p', { class: 'press-wrong', role: 'alert', hidden: true })
    const done = () => {
      const href = meant(address.value)
      if (!href) {
        no.hidden = false
        no.textContent = badLink
        address.setAttribute('aria-invalid', 'true')
        return address.focus()
      }
      close()
      const chain = editor.chain().focus()
      if (text) chain.insertContent({ type: 'text', text: text.value.trim() || address.value.trim(), marks: [{ type: 'link', attrs: { href } }] }).unsetMark('link').run()
      else chain.setTextSelection({ from, to }).setLink({ href }).setTextSelection(to).unsetMark('link').run()
    }
    const close = () => { linking.hidden = true }
    onEnter(address, done)
    if (text) onEnter(text, done)
    linking.replaceChildren(...[
      labelled('Address', address), text && labelled('Text', text), no,
      el('span', { class: 'press-row' }, el('button', { type: 'button', class: 'primary', onclick: done }, was ? 'Save link' : 'Add link'),
        was && el('button', { type: 'button', onclick: () => { close(); editor.chain().focus().unsetLink().run() } }, icon(Unlink), 'Remove link'),
        el('button', { type: 'button', onclick: () => { close(); editor.commands.focus() } }, 'Cancel')),
    ].filter(Boolean))
    linking.hidden = false
    place(linking, editor.view.coordsAtPos(from))
    address.focus()
    address.select()
  }
  linking.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return
    e.preventDefault()
    linking.hidden = true
    editor.commands.focus()
  })

  // --- The bar on a block

  const bar = el('div', { class: 'press-bar', role: 'group', hidden: true })
  let barFor = '', atBlock
  const position = () => atBlock.pos // it can change while the bar is the same
  const set = (name) => (value) => change(editor.view, position(), name, value)

  /** What can be set on a block of this kind: inputs that follow it when it changes. */
  function settings({ type, attrs }) {
    const field = (name, title, max, then = set(name)) => {
      const input = onEnter(el('input', { type: 'text', maxlength: max, 'data-attr': name, value: attrs[name] ?? '', autocomplete: 'off' }), () => editor.commands.focus())
      input.addEventListener('input', () => then(input.value, input))
      return labelled(title, input)
    }
    const one = (name, title, options) => labelled(title, select(options, String(attrs[name] ?? options[0][0]), (v) => set(name)(name === 'count' ? Number(v) : v), { 'data-attr': name }))
    const sides = [['left', 'Left'], ['center', 'Center'], ['right', 'Right']]
    switch (type.name) {
      case 'section': return [one('background', 'Background', [['plain', 'None'], ['tint', 'Tint'], ['accent', 'Accent'], ['dark', 'Dark']]), one('width', 'Width', [['text', 'Text'], ['wide', 'Wide']])]
      case 'callout': return [one('tone', 'Kind', [['info', 'Note'], ['tip', 'Tip'], ['warning', 'Warning']])]
      case 'latestPosts': return [one('count', 'Posts', Array.from({ length: 12 }, (_, i) => [String(i + 1), String(i + 1)]))]
      case 'codeBlock': return [field('language', 'Language', 20, (v, input) => {
        const ok = /^[a-z0-9+#-]*$/i.test(v)
        input.setAttribute('aria-invalid', String(!ok))
        if (ok) set('language')(v || null)
      })]
      case 'columns': return [el('button', { type: 'button', 'data-more': true, onclick: () => addColumn(editor.view, position()) }, icon(Columns3), 'Add column')]
      case 'button': return [field('label', 'Label', 80), field('href', 'Link to', 2000, (v, input) => {
        const href = meant(v)
        input.setAttribute('aria-invalid', String(!href))
        input.title = href ? '' : badLink
        if (href) set('href')(href)
      }), one('look', 'Look', [['primary', 'Filled'], ['secondary', 'Outlined']]), one('align', 'Place', sides)]
      case 'image': return [field('alt', 'Alt text', 300), field('caption', 'Caption', 300), one('size', 'Size', [['normal', 'Normal'], ['wide', 'Wide'], ['full', 'Full width']]),
        el('button', { type: 'button', onclick: async () => {
          const picture = await choosePicture(), pos = position()
          if (!picture || editor.state.doc.nodeAt(pos)?.type.name !== 'image') return
          editor.view.dispatch(editor.state.tr.setNodeAttribute(pos, 'src', picture.src).setNodeAttribute(pos, 'alt', picture.alt))
        } }, icon(ImagePlus), 'Replace')]
    }
    return []
  }

  function refresh() {
    if (editor.isDestroyed) return
    for (const s of states) s()
    lookForSlash()
    const { all, block, index } = picked(editor.state)
    const name = block?.node.type.name
    const plain = ['paragraph', 'heading', 'bulletList', 'orderedList', 'blockquote'].includes(name)
    const focused = root.contains(document.activeElement)
    const show = block && focused && !(quiet && editor.isFocused) && (mode === 'page' || !plain || all.length > 1) && slash.from == null && linking.hidden
    bar.hidden = !show
    if (!show) {
      barFor = ''
      return
    }
    atBlock = block
    const { state } = editor
    const kind = all.map((b) => b.node.type.name).join('>') + ':' + index
    if (kind !== barFor) {
      barFor = kind
      const across = name === 'column'
      const act = (title, shapes, doit, off) => button(title, shapes, () => { quiet = false; doit() }, { onmousedown: (e) => e.preventDefault(), 'data-off': off })
      bar.setAttribute('aria-label', names[name])
      bar.replaceChildren(
        el('span', { class: 'press-crumbs' }, all.map((b, i) => el('button', { type: 'button', 'aria-pressed': String(i === index), onmousedown: (e) => e.preventDefault(), onclick: () => {
          const now = picked(editor.state).all[i]
          if (now) editor.view.dispatch(pick(editor.state.tr, now.pos))
        } }, names[b.node.type.name]))),
        el('span', { class: 'press-acts' },
          act(across ? 'Move left' : `Move up (${keys('Alt+Shift+')}↑)`, across ? ArrowLeft : ArrowUp, () => move(editor.view, position(), -1), 'up'),
          act(across ? 'Move right' : `Move down (${keys('Alt+Shift+')}↓)`, across ? ArrowRight : ArrowDown, () => move(editor.view, position(), 1), 'down'),
          act('Duplicate', Copy, () => duplicate(editor.view, position()), 'copy'),
          act('Delete', Trash2, () => remove(editor.view, position()))),
        ...settings(block.node))
    }
    for (const input of bar.querySelectorAll('[data-attr]')) {
      const value = String(block.node.attrs[input.dataset.attr] ?? '')
      if (input !== document.activeElement && input.value !== value) input.value = value
    }
    const off = { up: !canMove(state, block.pos, -1), down: !canMove(state, block.pos, 1), copy: !canDuplicate(state, block.pos) }
    for (const b of bar.querySelectorAll('[data-off]')) b.disabled = off[b.dataset.off]
    const more = bar.querySelector('[data-more]')
    if (more) more.disabled = block.node.childCount > 3
    follow()
  }

  /** The bar is above its block, and stays in view while a long block scrolls. */
  function follow() {
    if (bar.hidden || !atBlock) return
    const dom = editor.view.nodeDOM(atBlock.pos)
    if (!dom?.getBoundingClientRect) return
    const frame = canvas.getBoundingClientRect(), at = dom.getBoundingClientRect()
    const top = Math.max(at.top - bar.offsetHeight - 6, tools.getBoundingClientRect().bottom + 4)
    bar.style.top = Math.min(top, Math.max(at.bottom + 6, at.top)) - frame.top + 'px'
    bar.style.left = Math.max(4, Math.min(at.left - frame.left, frame.width - bar.offsetWidth - 4)) + 'px'
  }
  addEventListener('scroll', follow, { passive: true, capture: true, signal })
  const resized = new ResizeObserver(follow)
  resized.observe(canvas)
  root.addEventListener('mousemove', () => { if (quiet) { quiet = false; refresh() } })
  root.addEventListener('focusout', () => setTimeout(refresh))
  root.addEventListener('focusin', (e) => { if (e.target !== editor.view.dom) setTimeout(refresh) })

  // What's open closes on a click beside it
  document.addEventListener('mousedown', (e) => {
    if (!adding.box.contains(e.target) && !opener?.contains(e.target)) closeAdd()
    if (!linking.contains(e.target)) linking.hidden = true
  }, { signal })
  // Under the last block there's always room to go on
  canvas.addEventListener('mousedown', (e) => {
    if (e.target !== canvas && e.target !== editor.view.dom) return
    if (e.clientY < (editor.view.dom.lastElementChild?.getBoundingClientRect().bottom ?? 0)) return
    e.preventDefault()
    addAtEnd(editor.view)
  })
  area.form?.addEventListener('submit', (e) => {
    if (!uploading(editor.state)) return
    e.preventDefault()
    e.stopImmediatePropagation()
    say('A picture is still uploading. Save when it\'s there.')
    root.scrollIntoView({ block: 'start' })
  }, { capture: true, signal })
  for (const l of area.labels ?? []) l.addEventListener('click', () => editor.commands.focus())

  canvas.addEventListener('keydown', (e) => {
    if (e.target === editor.view.dom) typing = !e.metaKey && !e.ctrlKey && !e.altKey && (e.key.length === 1 || ['Enter', 'Backspace', 'Delete'].includes(e.key))
  }, true)
  // In the text this is a link, and not the dashboard's own "Go to"
  editor.view.dom.addEventListener('keydown', (e) => { if (e.key.toLowerCase() === 'k' && (mac ? e.metaKey : e.ctrlKey)) e.stopPropagation() })
  canvas.prepend(bar)
  canvas.append(typed.box, linking)
  root.append(top, said, canvas, end, wrong)
  area.hidden = true
  area.after(root)
  refresh()
  return () => {
    gone.abort()
    resized.disconnect()
    editor.destroy()
    root.remove()
  }
}

/** What's saved isn't a document. It stays as it is until someone decides. */
function unreadable(area) {
  let off = () => note.remove()
  const note = el('div', { role: 'alert' }, el('p', {}, "This text isn't in the editor's format, so it's shown as it was saved."),
    el('button', { type: 'button', onclick: () => {
      area.value = '{"type":"doc","content":[]}'
      area.dispatchEvent(new Event('input', { bubbles: true }))
      note.remove()
      off = mount(area)
    } }, 'Start with an empty text'))
  area.hidden = false
  area.before(note)
  return () => off()
}
