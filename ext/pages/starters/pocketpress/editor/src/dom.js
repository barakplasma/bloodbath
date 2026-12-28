// Small helpers. Text always goes in as text, and a style is set from script, never as an attribute: the dashboard's
// security policy refuses style="...".

/** An element: el('button', { type: 'button', title: 'Bold', onclick }, icon, 'Bold'). */
export function el(tag, attrs = {}, ...content) {
  const e = document.createElement(tag)
  for (const [name, value] of Object.entries(attrs)) {
    if (name.startsWith('on')) e.addEventListener(name.slice(2), value)
    else if (value === true) e.setAttribute(name, '')
    else if (value != null && value !== false) e.setAttribute(name, value)
  }
  e.append(...content.flat().filter((c) => c != null && c !== false))
  return e
}

/** A Lucide icon, from its list of shapes. */
export function icon(shapes) {
  const make = (tag, attrs) => {
    const e = document.createElementNS('http://www.w3.org/2000/svg', tag)
    for (const [name, value] of Object.entries(attrs)) e.setAttribute(name, value)
    return e
  }
  const svg = make('svg', { viewBox: '0 0 24 24', class: 'press-icon', 'aria-hidden': 'true' })
  svg.append(...shapes.map(([tag, attrs]) => make(tag, attrs)))
  return svg
}

export const button = (label, shapes, onclick, attrs = {}) =>
  el('button', { type: 'button', title: label, 'aria-label': label, onclick, ...attrs }, icon(shapes))

let ids = 0
export const id = () => 'press-' + ++ids

/** A label and its input, in one line. */
export function labelled(label, input) {
  input.id ||= id()
  return el('span', { class: 'press-field' }, el('label', { for: input.id }, label), input)
}

/** A select: options are [value, label]. */
export function select(options, value, onchange, attrs = {}) {
  const s = el('select', { ...attrs, onchange: () => onchange(s.value) }, options.map(([v, label]) => el('option', { value: v }, label)))
  s.value = value
  return s
}

/** Enter in an input of the editor's own must not send the form around it. */
export function onEnter(input, act) {
  input.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || e.isComposing) return
    e.preventDefault()
    act?.()
  })
  return input
}

/** What's typed in the editor's own inputs isn't a change to the form: only the body is. */
export const apart = (e) => {
  for (const type of ['input', 'change']) e.addEventListener(type, (event) => event.stopPropagation())
  return e
}
