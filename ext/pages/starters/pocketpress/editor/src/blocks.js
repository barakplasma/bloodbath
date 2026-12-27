// Which block the cursor is in, and moving, copying, removing and adding blocks.
import { Extension } from '@tiptap/core'
import { Fragment } from '@tiptap/pm/model'
import { NodeSelection, Plugin, PluginKey, Selection, TextSelection } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'

export const names = {
  paragraph: 'Text', heading: 'Heading', bulletList: 'List', orderedList: 'Numbered list', blockquote: 'Quote', codeBlock: 'Code',
  horizontalRule: 'Divider', image: 'Picture', pictureSpot: 'Picture', button: 'Button', callout: 'Callout', section: 'Section',
  columns: 'Columns', column: 'Column', latestPosts: 'Latest posts', unknownBlock: 'Unknown block',
}
const closed = ['bulletList', 'orderedList', 'blockquote', 'codeBlock'] // one block, whatever is in it
const layouts = ['section', 'columns', 'column']

/** The blocks around the selection, from the outside in: [{ node, pos }]. Empty when it spans several outer blocks. */
export function path({ selection }) {
  const { $from, $to, node } = selection, out = []
  const depth = $from.sharedDepth($to.pos)
  for (let d = 1; d <= depth; d++) {
    out.push({ node: $from.node(d), pos: $from.before(d) })
    if (closed.includes($from.node(d).type.name)) return out
  }
  if (node?.isBlock) out.push({ node, pos: $from.pos })
  return out
}

const key = new PluginKey('pressPicked')

/** The block the bar is about: the one picked in the bar, or the innermost. */
export function picked(state) {
  const all = path(state), at = key.getState(state)
  const index = all.findIndex((b) => b.pos === at)
  return { all, index: index < 0 ? all.length - 1 : index, block: all[index < 0 ? all.length - 1 : index] }
}

export const pick = (tr, pos) => tr.setMeta(key, { pos })

/** Remembers the picked block, and marks it for the stylesheet. */
export const Picked = Extension.create({
  name: 'picked',
  addProseMirrorPlugins: () => [
    new Plugin({
      key,
      state: {
        init: () => null,
        apply(tr, at) {
          const set = tr.getMeta(key)
          if (set) return set.pos
          if (at == null || (tr.selectionSet && !tr.docChanged)) return null // the cursor moved
          const moved = tr.mapping.mapResult(at, 1)
          return moved.deleted ? null : moved.pos
        },
      },
      props: {
        decorations(state) {
          const { all, block } = picked(state), marks = []
          for (const b of all) {
            if (b === block && (layouts.includes(b.node.type.name) || b.node.type.name === 'callout' || key.getState(state) != null)) marks.push(Decoration.node(b.pos, b.pos + b.node.nodeSize, { class: 'press-on' }))
            else if (layouts.includes(b.node.type.name)) marks.push(Decoration.node(b.pos, b.pos + b.node.nodeSize, { class: 'press-around' }))
          }
          return DecorationSet.create(state.doc, marks)
        },
      },
    }),
  ],
})

/** Where a block goes when it's moved up (-1) or down (1), or undefined at the end. Layouts pass each other; everything else goes in and out of them. */
function destination(doc, pos, dir) {
  const node = doc.nodeAt(pos), $pos = doc.resolve(pos), parent = $pos.parent, type = node.type.name
  const next = parent.maybeChild($pos.index() + dir), edge = dir > 0 ? pos + node.nodeSize : pos
  if (next) {
    const into = next.type.name === 'section' ? type !== 'section' : next.type.name === 'columns' && !layouts.includes(type)
    if (!into) return edge + dir * next.nodeSize
    return edge + dir * (next.type.name === 'section' ? 1 : 2) // past the section's edge, or the row's and the column's
  }
  if (type === 'column') return
  if (['section', 'callout'].includes(parent.type.name)) return dir > 0 ? $pos.after() : $pos.before()
  if (parent.type.name === 'column') {
    const row = $pos.node(-1), beside = row.maybeChild($pos.index(-1) + dir)
    if (beside) return dir > 0 ? $pos.after() + 1 : $pos.before() - 1
    return dir > 0 ? $pos.after(-1) : $pos.before(-1)
  }
}

export const canMove = (state, pos, dir) => destination(state.doc, pos, dir) !== undefined

/** Takes a block out. What can't be empty gets an empty paragraph. */
function take(tr, pos) {
  const node = tr.doc.nodeAt(pos), alone = tr.doc.resolve(pos).parent.childCount === 1
  return alone ? tr.replaceWith(pos, pos + node.nodeSize, tr.doc.type.schema.nodes.paragraph.create()) : tr.delete(pos, pos + node.nodeSize)
}

/** The same cursor in a block that's somewhere else now. */
function follow(tr, selection, from, to) {
  const by = to - from
  if (selection instanceof NodeSelection) return tr.setSelection(NodeSelection.create(tr.doc, selection.from + by))
  return tr.setSelection(TextSelection.between(tr.doc.resolve(selection.anchor + by), tr.doc.resolve(selection.head + by)))
}

export function move(view, pos, dir) {
  const { state } = view, to = destination(state.doc, pos, dir)
  if (to === undefined) return false
  const node = state.doc.nodeAt(pos), tr = take(state.tr, pos)
  const at = tr.mapping.map(to, -dir)
  tr.insert(at, node)
  follow(tr, state.selection, pos, at)
  view.dispatch(pick(tr, at).scrollIntoView())
  return true
}

export const canDuplicate = (state, pos) => state.doc.nodeAt(pos).type.name !== 'column' || state.doc.resolve(pos).parent.childCount < 4

export function duplicate(view, pos) {
  const { state } = view, node = state.doc.nodeAt(pos), at = pos + node.nodeSize
  const tr = state.tr.insert(at, node)
  follow(tr, state.selection, pos, at)
  view.dispatch(pick(tr, at).scrollIntoView())
}

export function remove(view, pos) {
  const { state } = view, node = state.doc.nodeAt(pos), $pos = state.doc.resolve(pos), { tr } = state
  if (node.type.name === 'column' && $pos.parent.childCount === 2) {
    // one column isn't a row: what's in the other takes its place
    const other = $pos.parent.child(1 - $pos.index())
    tr.replaceWith($pos.before(), $pos.after(), other.content)
    tr.setSelection(Selection.near(tr.doc.resolve($pos.before()), 1))
  } else {
    take(tr, pos)
    tr.setSelection(Selection.near(tr.doc.resolve(Math.min(pos, tr.doc.content.size)), 1))
  }
  view.dispatch(tr.scrollIntoView())
  view.focus()
}

export function addColumn(view, pos) {
  const { state } = view, row = state.doc.nodeAt(pos), at = pos + row.nodeSize - 1
  const tr = state.tr.insert(at, state.schema.nodes.column.createAndFill())
  tr.setSelection(TextSelection.create(tr.doc, at + 2))
  view.dispatch(tr.scrollIntoView())
  view.focus()
}

/** Changes a block's attribute and leaves the cursor where it is. */
export function change(view, pos, name, value) {
  view.dispatch(view.state.tr.setNodeAttribute(pos, name, value))
}

/** Puts blocks at the cursor: in place of the empty paragraph it's in, or after the block it's in. A section goes between the outer blocks. */
export function insert(view, blocks) {
  const { state } = view, nodes = blocks.map((b) => state.schema.nodeFromJSON(b))
  const all = path(state), { $from, empty } = state.selection
  const outer = nodes[0].type.name === 'section', columns = nodes[0].type.name === 'columns'
  let at = all.length - 1
  if (outer) at = 0
  else if (columns) at = all.some((b) => b.node.type.name === 'columns') ? all.findIndex((b) => b.node.type.name === 'columns') : at
  const block = all[at], { tr } = state
  let from = block ? block.pos + block.node.nodeSize : state.doc.content.size, to = from
  if (empty && block?.node.type.name === 'paragraph' && !$from.parent.content.size) from = block.pos
  tr.replaceWith(from, to, Fragment.from(nodes))
  land(tr, from)
  view.dispatch(tr.scrollIntoView())
  view.focus()
}

/** The cursor in what was just added: its first text, or the block itself. */
export function land(tr, at) {
  const node = tr.doc.nodeAt(at)
  if (!node) return tr
  return tr.setSelection(node.isAtom ? NodeSelection.create(tr.doc, at) : Selection.near(tr.doc.resolve(at + 1), 1))
}

/** An empty paragraph at the end, with the cursor in it. */
export function addAtEnd(view) {
  const { state } = view, { doc } = state, { tr } = state
  const last = doc.lastChild
  if (last.type.name !== 'paragraph' || last.content.size) tr.insert(doc.content.size, state.schema.nodes.paragraph.create())
  tr.setSelection(TextSelection.create(tr.doc, tr.doc.content.size - 1))
  view.dispatch(tr.scrollIntoView())
  view.focus()
}
