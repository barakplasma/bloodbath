// Between the saved body and the editor's own document. Loading never drops anything: a block, a piece of text or a kind
// of formatting this editor doesn't know is put in a box that shows its name, and is saved again exactly as it was.
import { problem } from './contract.js'

const lists = { bulletList: 'listItem', orderedList: 'listItem', columns: 'column' }
const holds = ['listItem', 'blockquote', 'callout', 'section', 'column'] // blocks
const lines = ['paragraph', 'heading'] // text
const alone = ['horizontalRule', 'image', 'button', 'latestPosts']
const known = [...Object.keys(lists), ...holds, ...lines, ...alone, 'codeBlock']

const doc = (...content) => ({ type: 'doc', content })
const empty = () => ({ type: 'paragraph' })
const strange = (type, json) => ({ type, attrs: { json: JSON.stringify(json) ?? 'null' } })

/** Whether the server takes a node with these attributes, whatever is in it. */
function fits({ type, attrs }) {
  const shell = { type, attrs, content: type === 'columns' ? [{ type: 'column', content: [] }, { type: 'column', content: [] }] : [] }
  if (type === 'listItem') return !problem(doc({ type: 'bulletList', content: [shell] }))
  if (type === 'column') return !problem(doc({ type: 'columns', content: [shell, { type: 'column', content: [] }] }))
  return !problem(doc(shell))
}

function takeText(n) {
  if (n?.type === 'hardBreak') return { type: 'hardBreak' }
  if (n?.type !== 'text' || typeof n.text !== 'string' || (n.marks != null && !Array.isArray(n.marks))) return strange('unknownText', n)
  if (!n.text) return
  const marks = (n.marks ?? []).map((m) => (problem(doc({ type: 'paragraph', content: [{ type: 'text', text: 'x', marks: [m] }] })) ? strange('unknownMark', m) : m))
  return { type: 'text', text: n.text, ...(marks.length && { marks }) }
}

function takeBlock(n, inside) {
  const only = lists[inside]
  if (!known.includes(n?.type) || (only ? n.type !== only : ['listItem', 'column'].includes(n.type)) || (n.content != null && !Array.isArray(n.content)) || !fits(n)) return strange('unknownBlock', n)
  const attrs = n.attrs ?? {}, content = n.content ?? []
  const node = { type: n.type, ...(n.attrs && { attrs }) }
  if (alone.includes(n.type)) return content.length ? strange('unknownBlock', n) : node
  if (n.type === 'codeBlock') {
    if (problem(doc({ type: 'codeBlock', content }))) return strange('unknownBlock', n)
    return { ...node, content: content.filter((t) => t.text).map(({ type, text }) => ({ type, text })) }
  }
  if (lines.includes(n.type)) return { ...node, content: content.map(takeText).filter(Boolean) }
  const taken = content.map((c) => takeBlock(c, n.type))
  if (lists[n.type]) {
    // a list with something else between its items can't be drawn as one
    const odd = !taken.length || taken.some((c) => c.type === 'unknownBlock') || (n.type === 'columns' && (taken.length < 2 || taken.length > 4))
    return odd ? strange('unknownBlock', n) : { ...node, content: taken }
  }
  return { ...node, content: taken.length ? taken : [empty()] }
}

/** The editor's document for a saved body, or undefined when what's saved isn't a document at all. */
export function load(text) {
  let body = null
  try {
    if (text.trim()) body = JSON.parse(text)
  } catch {
    return
  }
  if (body == null || body === '') return doc(empty())
  if (body.type !== 'doc' || (body.content != null && !Array.isArray(body.content))) return
  const content = (body.content ?? []).map((n) => takeBlock(n, 'doc'))
  return doc(...(content.length ? content : [empty()]))
}

const kept = (attrs) => Object.fromEntries(Object.entries(attrs ?? {}).filter(([, v]) => v != null && v !== ''))

function giveMark(m) {
  if (m.type === 'unknownMark') return JSON.parse(m.attrs.json)
  return m.type === 'link' ? { type: 'link', attrs: { href: m.attrs.href } } : { type: m.type }
}

function give(n) {
  if (n.type === 'unknownBlock' || n.type === 'unknownText') return JSON.parse(n.attrs.json)
  if (n.type === 'pictureSpot') return // a place for a picture that wasn't chosen yet
  if (n.type === 'text') return { type: 'text', text: n.text, ...(n.marks?.length && { marks: n.marks.map(giveMark) }) }
  const attrs = kept(n.attrs)
  if (n.type === 'orderedList') {
    delete attrs.type
    if (!(Number.isInteger(attrs.start) && attrs.start >= 0 && attrs.start <= 100000) || attrs.start === 1) delete attrs.start
  }
  if (n.type === 'button') attrs.label ??= ''
  if (n.type === 'codeBlock' && !fits({ type: n.type, attrs })) delete attrs.language
  const content = n.content?.map(give).filter((c) => c !== undefined)
  return {
    type: n.type,
    ...(Object.keys(attrs).length && { attrs }),
    ...((content?.length || lists[n.type] || holds.includes(n.type)) && { content: content ?? [] }),
  }
}

/** The body to save, from the editor's JSON. */
export function save(json) {
  const content = json.content.map(give).filter((c) => c !== undefined)
  const blank = content.length === 1 && content[0].type === 'paragraph' && !content[0].content
  return doc(...(blank ? [] : content))
}
