// Choosing a picture from Media, and the picker for a form's cover.
import { ImagePlus, Trash2, Upload, X } from 'lucide'
import { imageAddress } from './contract.js'
import { button, el, icon, id } from './dom.js'
import { source, upload } from './upload.js'

export const accept = 'image/jpeg,image/png,image/webp,image/gif'

/** Opens Media over the page. The answer is { src, alt }, or undefined when it was closed. */
export function choosePicture() {
  return new Promise((done) => {
    let page = 0, chosen
    const said = el('p', { role: 'alert', hidden: true }), grid = el('div', { class: 'press-grid' })
    const none = el('p', { class: 'press-none', hidden: true }, 'No pictures yet. Upload the first.')
    const more = el('button', { type: 'button', hidden: true, onclick: () => next() }, 'Show more')
    const say = (text) => { said.hidden = !text; said.textContent = text }
    const file = el('input', { type: 'file', accept, hidden: true, tabindex: '-1' })
    const add = el('button', { type: 'button', class: 'primary', onclick: () => file.click() }, icon(Upload), 'Upload a picture')
    file.addEventListener('change', async () => {
      if (!file.files[0]) return
      add.disabled = true
      say('')
      try {
        chosen = await upload(file.files[0])
        box.close()
      } catch (e) {
        say(e.message)
      }
      add.disabled = false
      file.value = ''
    })
    const next = async () => {
      try {
        const { items, last } = await source.list(++page)
        const made = items.map((m) => el('button', { type: 'button', title: m.alt || 'No alt text', 'aria-label': m.alt || 'Picture without alt text', onclick: () => { chosen = m; box.close() } }, el('img', { src: m.thumb, alt: '', loading: 'lazy' })))
        grid.append(...made)
        more.hidden = page >= last
        none.hidden = grid.childElementCount > 0
        if (page > 1) made[0]?.focus()
      } catch (e) {
        page--
        say(e.message)
      }
    }
    const title = id()
    const box = el('dialog', { class: 'press-dialog', 'aria-labelledby': title },
      el('div', { class: 'press-dialog-head' }, el('strong', { id: title }, 'Choose a picture'), add, button('Close', X, () => box.close())),
      el('div', { class: 'press-dialog-body' }, said, none, grid, more), file)
    box.addEventListener('mousedown', (e) => { if (e.target === box) box.close() })
    box.addEventListener('close', () => { box.remove(); done(chosen && { src: chosen.src, alt: chosen.alt }) })
    document.body.append(box)
    box.showModal()
    next()
  })
}

/** <input name="cover" data-press-image>: a picture with buttons, instead of its address. */
export function cover(input) {
  const alt = input.form?.elements[input.name + '_alt']
  const label = input.labels?.[0]?.textContent.trim() || 'Picture'
  const said = el('p', { role: 'alert', hidden: true })
  const view = el('div', { class: 'press-cover-view' })
  const file = el('input', { type: 'file', accept, hidden: true, tabindex: '-1' })
  const say = (text) => { said.hidden = !text; said.textContent = text }
  const set = (src, text) => {
    const was = input.value
    input.value = src
    if (alt && src !== was) alt.value = text ?? ''
    input.dispatchEvent(new Event('input', { bubbles: true }))
    say('')
    show()
  }
  const send = async (picture) => {
    const before = input.value ? alt?.value : ''
    up.disabled = true
    say('')
    try {
      const made = await upload(picture)
      // the text can be typed before the picture is there
      set(made.src, alt && alt.value !== before ? alt.value : made.alt)
    } catch (e) {
      say(e.message)
    }
    up.disabled = false
  }
  const choose = el('button', { type: 'button', onclick: async () => { const p = await choosePicture(); if (p) set(p.src, p.alt); choose.focus() } }, icon(ImagePlus), 'Choose from Media')
  const up = el('button', { type: 'button', onclick: () => file.click() }, icon(Upload), 'Upload')
  const off = el('button', { type: 'button', onclick: () => { set('', ''); choose.focus() } }, icon(Trash2), 'Remove')
  const box = el('div', { class: 'press-cover', role: 'group', 'aria-label': label }, view, el('div', { class: 'press-cover-buttons' }, choose, up, off), said, file)
  const show = () => {
    const src = imageAddress(input.value)
    view.hidden = !input.value
    view.replaceChildren(src ? el('img', { src, alt: alt?.value ?? '' }) : input.value)
    off.hidden = !input.value
  }
  file.addEventListener('change', async () => { if (file.files[0]) await send(file.files[0]); file.value = '' })
  file.addEventListener('input', (e) => e.stopPropagation())
  box.addEventListener('dragover', (e) => { if (e.dataTransfer.types.includes('Files')) e.preventDefault() })
  box.addEventListener('drop', (e) => {
    if (!e.dataTransfer.files[0]) return
    e.preventDefault()
    send(e.dataTransfer.files[0])
  })
  input.hidden = true
  input.after(box)
  show()
}
