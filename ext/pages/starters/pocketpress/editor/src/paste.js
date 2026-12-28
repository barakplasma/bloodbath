// What's pasted or dropped: clean blocks from Word, Google Docs and web pages, and picture files into Media.
import { Extension } from '@tiptap/core'
import { Fragment, Slice } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import { land } from './blocks.js'
import { el } from './dom.js'
import { ownImage } from './schema.js'
import { upload } from './upload.js'

const styleOf = (e) => e.getAttribute('data-style') ?? ''
const has = (e, pattern) => pattern.test(styleOf(e))

/** Word writes a list as paragraphs with a style that says so. */
function wordLists(body) {
  let open = [] // [{ level, list, item }]
  for (const p of [...body.querySelectorAll('p,h1,h2,h3,h4,h5,h6')]) {
    const [, name, depth] = styleOf(p).match(/mso-list:\s*(\S+)[^;]*\blevel(\d+)/i) ?? [], level = Number(depth)
    if (!level) {
      open = []
      continue
    }
    if (open.length && open[0].list !== p.previousElementSibling) open = []
    // the bullet or number is typed out, in a part marked Ignore
    const marker = [...p.querySelectorAll('[data-style]')].find((e) => has(e, /mso-list:\s*ignore/i))
    const sign = (marker?.textContent ?? '').trim()
    marker?.remove()
    const tag = /^\(?([0-9]+|[a-z]{1,4})[.)]/i.test(sign) ? 'ol' : 'ul'
    while (open.length && (open.at(-1).level > level || (open.at(-1).level === level && open.at(-1).name !== name))) open.pop()
    if (open.at(-1)?.level !== level) {
      const list = document.createElement(tag), inside = open.at(-1)?.item
      if (inside) inside.append(list)
      else p.before(list)
      open.push({ level, name, list })
    }
    const item = document.createElement('li'), text = document.createElement('p')
    text.append(...p.childNodes)
    item.append(text)
    open.at(-1).list.append(item)
    open.at(-1).item = item
    p.remove()
  }
}

/** Pasted HTML with only what the editor has blocks for, and how many pictures were left out. */
export function clean(html) {
  // Style attributes are renamed before they're parsed: the page's security policy refuses them.
  const safe = html.replace(/<[a-z][^>]*>/gi, (tag) => tag.replace(/(\s)style\s*=/gi, '$1data-style='))
    .replace(/<!\[if [^\]]*\]>|<!\[endif\]>/gi, '')
  const { body } = new DOMParser().parseFromString(safe, 'text/html')
  let pictures = 0
  const ours = body.querySelector('[data-pm-slice]') // copied from an editor like this one
  for (const e of body.querySelectorAll('script,style,meta,link,title,template,iframe,object,svg,o\\:p:empty,head')) e.remove()
  if (!ours) {
    wordLists(body)
    // There are no tables: each cell is a paragraph
    for (const cell of body.querySelectorAll('td,th')) {
      if (cell.querySelector('p,h1,h2,h3,h4,h5,h6,ul,ol,div,pre,blockquote,table')) continue
      const text = document.createElement('p')
      text.append(...cell.childNodes)
      cell.append(text)
    }
  }
  for (const e of [...body.querySelectorAll('*')]) {
    if (e.tagName === 'IMG') {
      if (ownImage(e.getAttribute('src') ?? '')) continue
      if (e.getAttribute('width') !== '1') pictures++
      e.remove()
      continue
    }
    if (ours) continue
    // Google Docs puts everything in a <b> that isn't bold, and Word and it write formatting as styles
    const style = styleOf(e)
    if (['B', 'STRONG'].includes(e.tagName) && /font-weight:\s*(normal|[1-4]00)/i.test(style)) {
      e.replaceWith(...e.childNodes)
      continue
    }
    const heading = /^H[1-6]$/.test(e.tagName)
    if (e.tagName === 'SPAN') {
      const wrap = []
      if (/font-weight:\s*(bold|[6-9]00)/i.test(style) && !e.closest('h1,h2,h3,h4,h5,h6')) wrap.push('strong')
      if (/font-style:\s*italic/i.test(style)) wrap.push('em')
      if (/text-decoration[^;]*line-through/i.test(style)) wrap.push('s')
      let to = e
      for (const tag of wrap) {
        const w = document.createElement(tag)
        w.append(...to.childNodes)
        to.append(w)
        to = w
      }
    }
    const align = style.match(/text-align:\s*(center|right)/i)?.[1]
    if (align && (heading || e.tagName === 'P')) e.setAttribute('data-align', align.toLowerCase())
    e.removeAttribute('data-style')
  }
  const result = () => ({ html: body.innerHTML, pictures, text: body.textContent.trim() })
  if (ours) return result()
  // Bold in a heading says nothing, and a paragraph of nothing is only space
  for (const e of body.querySelectorAll('h1,h2,h3,h4,h5,h6')) for (const b of e.querySelectorAll('b,strong')) b.replaceWith(...b.childNodes)
  for (const e of body.querySelectorAll('p,h1,h2,h3,h4,h5,h6')) {
    if (!e.textContent.replace(/\u00a0/g, ' ').trim() && !e.querySelector('img')) e.remove()
  }
  // Google Docs has a line break between blocks
  for (const e of body.querySelectorAll('br')) {
    const near = [e.previousElementSibling, e.nextElementSibling]
    if (near.some((n) => n && /^(P|H[1-6]|UL|OL|DIV|BLOCKQUOTE|TABLE)$/.test(n.tagName)) || e.className === 'Apple-interchange-newline') e.remove()
  }
  return result()
}

/** A post has no layouts: what's in them stays. */
function flat(fragment) {
  const out = []
  fragment.forEach((n) => {
    if (['section', 'columns', 'column', 'callout'].includes(n.type.name)) flat(n.content).forEach((c) => out.push(c))
    else if (!['button', 'latestPosts', 'pictureSpot'].includes(n.type.name)) out.push(n)
  })
  return Fragment.from(out)
}

const key = new PluginKey('pressUploads')
const isPicture = (f) => f.type.startsWith('image/')

/** Uploads files and puts the pictures at pos when they're there. */
export async function addPictures(view, files, pos, said) {
  said('')
  const problems = []
  await Promise.all([...files].map(async (file) => {
    const mark = {}
    view.dispatch(view.state.tr.setMeta(key, { add: { mark, pos, name: file.name } }))
    let made
    try {
      made = await upload(file)
    } catch (e) {
      problems.push(e.message)
    }
    if (view.isDestroyed) return
    const at = key.getState(view.state).find(undefined, undefined, (spec) => spec.mark === mark)[0]?.from
    const tr = view.state.tr.setMeta(key, { remove: mark })
    if (made && at !== undefined) {
      const $at = tr.doc.resolve(at), node = view.state.schema.nodes.image.create({ src: made.src, alt: made.alt })
      const inText = $at.parent.isTextblock
      if (inText && !$at.parent.content.size) {
        tr.replaceWith($at.before(), $at.after(), node)
        land(tr, $at.before())
      } else {
        const to = !inText ? at : $at.parentOffset === 0 ? $at.before() : $at.after()
        tr.insert(to, node)
        land(tr, to)
      }
    }
    view.dispatch(tr)
  }))
  if (problems.length) said(problems.join(' '))
}

export const uploading = (state) => key.getState(state).find().length > 0

export const Paste = Extension.create({
  name: 'pressPaste',
  priority: 2000, // before a list's own way with pasted text
  addOptions: () => ({ mode: 'post', said: () => {} }),
  addProseMirrorPlugins() {
    const { mode, said } = this.options
    const left = (n) => said(n === 1 ? "A picture from another site was left out. Save it to your computer and upload it here." : `${n} pictures from another site were left out. Save them to your computer and upload them here.`)
    return [
      new Plugin({
        key,
        state: {
          init: () => DecorationSet.empty,
          apply(tr, set) {
            const { add, remove } = tr.getMeta(key) ?? {}
            set = set.map(tr.mapping, tr.doc)
            if (add) {
              const { mark, pos, name } = add
              return set.add(tr.doc, [Decoration.widget(pos, () => el('span', { class: 'press-uploading', role: 'status' }, `Uploading ${name || 'a picture'}…`), { mark, side: 1 })])
            }
            return remove ? set.remove(set.find(undefined, undefined, (spec) => spec.mark === remove)) : set
          },
        },
        props: {
          decorations: (state) => key.getState(state),
          transformPastedHTML(html) {
            const { html: out, pictures } = clean(html)
            if (pictures) left(pictures)
            return out
          },
          transformPasted(slice) {
            if (mode === 'page') return slice
            let layouts = false
            slice.content.descendants((n) => { if (['section', 'columns', 'callout', 'button', 'latestPosts', 'pictureSpot'].includes(n.type.name)) layouts = true })
            return layouts ? new Slice(flat(slice.content), 0, 0) : slice
          },
          handlePaste(view, event) {
            const files = [...(event.clipboardData?.files ?? [])]
            if (!files.some(isPicture)) return false
            // Word also gives a picture of the text; a copied picture has no text with it
            const html = event.clipboardData.getData('text/html')
            if (html && clean(html).text) return false
            addPictures(view, files, view.state.selection.to, said)
            return true
          },
          handleDrop(view, event, slice, moved) {
            const files = [...(event.dataTransfer?.files ?? [])]
            if (moved || !files.length) return false
            event.preventDefault()
            const at = view.posAtCoords({ left: event.clientX, top: event.clientY })
            addPictures(view, files, at?.pos ?? view.state.doc.content.size, said)
            return true
          },
        },
      }),
    ]
  },
})
