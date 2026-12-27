// Posts, Pages, Comments, Media, the menu and the site's settings in PocketBase's own dashboard. ../../classic.pb.ts adds
// this file to it. The same screens for Superdash are in pb_pages/_superdash, at the same addresses, and the +superdash.ts
// files there decide the links, the tabs and who may open what in both dashboards. The screens all save through the API, as the
// signed-in account, so the API rules and the hooks decide what may be saved. What's checked here is only for a better message.
if (!window.pocketone?.screen) return // Superdash is off, and with it the menu

const quiet = { requestKey: null }
const file = (name) => app.pb.buildURL('/_/extensions/pocketpress/' + name)
const css = (name) => document.head.append(t.link({ rel: 'stylesheet', href: file(name) }))
css('editor.css')
css('classic.css')
let loading
const loadEditor = () => (loading ??= import(file('editor.js')).catch((err) => { loading = null; throw err }))

/** What the signed-in account may do, as pb_hooks/pocketpress/can.ts has it. */
async function person() {
  const { you } = await app.pb.send('/api/pocketpress/site', quiet), { may } = you
  return { id: you.id, staff: you.account === 'staff', all: may.edit_everyones_posts, writes: may.write_posts, publishes: may.publish_posts, pages: may.edit_pages_menu_and_settings }
}
const mayEdit = (me, p) => (me.all || (me.writes && p.author === me.id)) && (me.publishes || p.status !== 'published')

// ---- small parts ----

const icon = (name) => t.i({ className: name, ariaHidden: true })
const txt = (...words) => t.span({ className: 'txt' }, ...words)
const muted = (...words) => t.div({ className: 'txt-hint txt-sm' }, ...words)
const spinner = () => t.div({ className: 'block txt-center p-base' }, t.span({ className: 'loader lg' }))
const button = (label, props, name) => t.button({ type: 'button', ...props, className: `btn ${props.className ?? ''}` }, name ? icon(name) : null, txt(label))
const link = (label, href, props, name) => t.a({ href, ...props, className: `btn ${props?.className ?? ''}` }, name ? icon(name) : null, txt(label))
const outside = { target: '_blank', rel: 'noopener' }
const fail = (err) => { if (!err?.isAbort) app.checkApiError(err) }
const now = () => new Date().toISOString().replace('T', ' ')
const minute = (d) => d.slice(0, 16) + ' UTC'
const confirm = (words, yes, yesButton = 'Delete') => app.modals.confirm(words, yes, null, { yesButton, noButton: 'Cancel' })

const states = { draft: ['Draft', ''], review: ['In review', 'warning'], scheduled: ['Scheduled', 'info'], published: ['Published', 'success'] }
const stateOf = (p) => (p.status === 'published' && p.published_at > now() ? 'scheduled' : p.status)
const badge = (p) => t.span({ className: 'label ' + states[stateOf(p)][1] }, states[stateOf(p)][0])

function field(label, input, help) {
  const id = 'press_' + app.utils.randomString()
  return t.div({ className: 'press-field-box' },
    t.div({ className: 'field' }, t.label({ htmlFor: id }, label), input(id)),
    help ? t.div({ className: 'field-help' }, help) : null)
}
const text = (data, name, label, help, props = {}) =>
  field(label, (id) => t.input({ id, name, type: 'text', value: () => data[name], oninput: (e) => (data[name] = e.target.value), ...props }), help)
const area = (data, name, label, help, props = {}) =>
  field(label, (id) => t.textarea({ id, name, rows: 3, value: () => data[name], oninput: (e) => (data[name] = e.target.value), ...props }), help)
function toggle(data, name, label, help) {
  const id = 'press_' + app.utils.randomString()
  return t.div({ className: 'press-field-box' },
    t.div({ className: 'field' }, t.input({ id, name, type: 'checkbox', className: 'switch', checked: () => data[name], onchange: (e) => (data[name] = e.target.checked) }), t.label({ htmlFor: id }, txt(label))),
    help ? t.div({ className: 'field-help' }, help) : null)
}
/** none is what it says when nothing is chosen. */
const choice = (data, name, label, options, none, help) =>
  field(label, (id) => app.components.select({ id, name, options, placeholder: none, value: () => data[name], onchange: (chosen) => (data[name] = chosen?.[0]?.value ?? '') }), help)

/** A page with the menu's tabs beside it. within is the list a form belongs to: its name and address. */
function layout({ here, title, within, actions = [], wide, onunmount }, ...content) {
  app.store.title = heading = title
  return t.div({ className: 'page page-press', onunmount },
    here.sidebar(),
    t.div({ className: 'page-content full-height' },
      t.header({ className: 'page-header' },
        t.nav({ className: 'breadcrumbs' }, within ? t.a({ href: within[1] }, within[0]) : title === here.label ? null : t.div({}, here.label), t.div({}, title)),
        t.div({ className: 'page-header-primary-btns' }, ...actions)),
      wide ? content : t.div({ className: 'wrapper m-b-base' }, ...content),
      t.footer({ className: 'page-footer' }, app.components.credits())))
}

/** A screen of a folder of pb_pages/_superdash. here is where it is in the menu. */
const page = (at, draw) => pocketone.screen(at, async (route, here) => draw({ ...await person(), here }, route))

// ---- what's typed and not saved ----

let heading = '' // the open page's title
let unsaved = null // while a form is open: whether leaving it loses something
let back = false
window.addEventListener('hashchange', (e) => {
  if (back) return e.stopImmediatePropagation()
  if (!unsaved?.()) return
  // The router comes after this. The address goes back, and so does what the dashboard's other listeners made of it.
  e.stopImmediatePropagation()
  const to = location.hash
  history.replaceState(null, '', e.oldURL)
  back = true
  window.dispatchEvent(new HashChangeEvent('hashchange'))
  back = false
  app.store.title = heading
  confirm('You have unsaved changes. Do you really want to leave this page?', () => {
    unsaved = null
    location.hash = to
  }, 'Leave')
})
window.addEventListener('beforeunload', (e) => { if (unsaved?.()) e.preventDefault() })

// ---- lists of posts and pages ----

/** A list that's read a page at a time. */
function list(collection, options) {
  const data = store({ rows: [], page: 0, last: 1, loading: false })
  let asked = 0
  data.more = async (again) => {
    const mine = ++asked, page = again ? 1 : data.page + 1
    data.loading = true
    try {
      const { items, totalPages } = await app.pb.collection(collection).getList(page, 30, { ...options(), ...quiet })
      if (mine === asked) Object.assign(data, { rows: page === 1 ? items : [...data.rows, ...items], page, last: totalPages })
    } catch (err) {
      if (mine === asked) fail(err)
    }
    if (mine === asked) data.loading = false
  }
  return data
}
const showMore = (data) => () => data.page && data.page < data.last
  ? t.div({ className: 'txt-center m-t-sm' }, button('Show more', { className: 'secondary', disabled: () => data.loading, onclick: () => data.more() })) : null

function table(data, heads, row, empty) {
  return t.div({ className: 'page-table-wrapper' }, t.table({ className: 'responsive-table' },
    t.thead({ className: 'sticky' }, t.tr({}, ...heads.map((h) => t.th({}, h)))),
    t.tbody({}, () => data.rows.length ? data.rows.map(row)
      : t.tr({}, t.td({ colSpan: heads.length, className: 'txt-center txt-hint' }, data.loading ? t.span({ className: 'loader' }) : empty())))))
}
const openRow = (href, ...cells) => t.tr({
  tabIndex: 0, className: 'handle', onclick: (e) => { if (!e.target.closest('a,button')) location.hash = href },
  onkeydown: (e) => { if (e.target === e.currentTarget && e.key === 'Enter') location.hash = href },
}, ...cells)

const search = (find, status, placeholder, choices) => t.div({ className: 'press-find' },
  app.components.searchbar({ placeholder, value: () => find.q, onsubmit: (q) => { find.q = q.trim(); find.go() } }),
  choices ? t.div({ className: 'field press-status' }, app.components.select({
    required: true, options: [{ value: '', label: 'Any status' }, ...choices.map((s) => ({ value: s, label: states[s][0] }))],
    value: () => find.status, onchange: (chosen) => { find.status = chosen?.[0]?.value ?? ''; find.go() },
  })) : null)

const byState = {
  draft: 'status = "draft"', review: 'status = "review"',
  published: 'status = "published" && published_at <= @now', scheduled: 'status = "published" && published_at > @now',
}

page('#/posts', (me) => {
  const find = store({ q: '', status: '', everyone: me.all })
  const data = list('posts', () => ({
    sort: '-updated', expand: 'author', fields: 'id,title,slug,status,published_at,updated,author,expand.author.name',
    filter: app.pb.filter([!find.everyone && 'author = {:me}', find.q && '(title ~ {:q} || excerpt ~ {:q} || author.name ~ {:q})', byState[find.status]].filter(Boolean).join(' && '), { me: me.id, q: find.q }),
  }))
  find.go = () => data.more(true)
  find.go()
  const whose = (everyone, label) => t.button({ type: 'button', className: () => `btn sm ${find.everyone === everyone ? 'secondary' : 'transparent'}`, 'html-aria-pressed': () => String(find.everyone === everyone), onclick: () => { find.everyone = everyone; find.status = ''; find.go() } }, txt(label))
  return layout({ here: me.here, title: 'Posts', wide: true, actions: [link('Write a post', '#/posts/new', {}, 'ri-add-line')] },
    me.all ? null : t.div({ className: 'flex gap-5 m-b-sm' }, whose(false, 'Yours'), whose(true, "Everyone's")),
    // others' posts are only there once they're published
    () => search(find, true, 'Search posts', me.all || !find.everyone ? Object.keys(states) : null),
    table(data, ['Post', 'Status', 'Edited', ''], (p) => openRow('#/posts/' + p.id,
      t.td({}, t.a({ href: '#/posts/' + p.id, className: 'txt-bold' }, p.title), muted(p.expand?.author?.name ?? 'No author')),
      t.td({}, badge(p), p.status === 'published' && p.published_at ? muted(stateOf(p) === 'scheduled' ? minute(p.published_at) : p.published_at.slice(0, 10)) : null),
      t.td({}, p.updated.slice(0, 10)),
      t.td({ className: 'min-width txt-right' }, stateOf(p) === 'published' ? link('See it', '/blog/' + p.slug, { className: 'sm transparent', ...outside }, 'ri-external-link-line') : null)),
    () => find.q || find.status ? 'No posts match.' : 'No posts yet.'),
    showMore(data))
})

const homeOf = async () => (await app.pb.collection('site').getOne('pocketpresssite', quiet)).home
const addressOf = (p, home) => (p.id === home && p.status === 'published' ? '/' : '/' + p.slug)

page('#/pages', async (me) => {
  const find = store({ q: '', status: '' }), home = await homeOf()
  const data = list('pages', () => ({
    sort: 'title', fields: 'id,title,slug,status,in_nav,nav_label,updated',
    filter: app.pb.filter([find.q && '(title ~ {:q} || slug ~ {:q})', find.status && 'status = {:status}'].filter(Boolean).join(' && '), { q: find.q, status: find.status }),
  }))
  find.go = () => data.more(true)
  find.go()
  return layout({ here: me.here, title: 'Pages', wide: true, actions: [link('Add a page', '#/pages/new', {}, 'ri-add-line')] },
    search(find, true, 'Search pages', ['draft', 'published']),
    table(data, ['Page', 'Status', 'In the menu', 'Edited', ''], (p) => openRow('#/pages/' + p.id,
      t.td({}, t.a({ href: '#/pages/' + p.id, className: 'txt-bold' }, p.title), muted(addressOf(p, home))),
      t.td({}, badge(p), p.id === home ? t.span({ className: 'label info m-l-5' }, 'Home page') : null),
      t.td({}, p.in_nav ? p.nav_label || p.title : t.span({ className: 'txt-hint' }, 'No')),
      t.td({}, p.updated.slice(0, 10)),
      t.td({ className: 'min-width txt-right' }, p.status === 'published' ? link('See it', addressOf(p, home), { className: 'sm transparent', ...outside }, 'ri-external-link-line') : null)),
    () => find.q || find.status ? 'No pages match.' : 'No pages yet.'),
    showMore(data))
})

// ---- writing ----

const nothing = '{"type":"doc","content":[{"type":"paragraph"}]}'
const bodyText = (body) => (body ? JSON.stringify(body) : nothing)
const missing = Symbol()

/** The record in the address: null for a new one, or missing. */
async function find(collection, id) {
  if (id === 'new') return null
  try {
    return await app.pb.collection(collection).getOne(id, quiet)
  } catch (err) {
    if (err.status !== 404) throw err
    return missing
  }
}

/** Saying that there's nothing at this address. */
const gone = (me, within) => layout({ here: me.here, title: 'Not found', within }, t.p({}, "This isn't here any more. Someone may have deleted it."), link('Back to ' + within[0], within[1], { className: 'secondary' }))

/**
 * The form of a post or a page. values(record) is what it shows, send(values, status) what's saved of it, and buttons(record)
 * the ways to save: [label, status, primary].
 */
async function writing({ me, record, collection, kind, within, home, values, send, beside, buttons, said, look }) {
  const editor = await loadEditor()
  const data = store({ ...values(record, editor), record, saving: false })
  const keys = Object.keys(data).filter((key) => !['record', 'saving'].includes(key))
  const shown = () => JSON.stringify(keys.map((key) => data[key]))
  let before = shown(), off, form
  const mine = (unsaved = () => shown() !== before)

  /** Saves the form. It answers with the saved record, or nothing when it was refused. */
  async function save(status) {
    if (data.saving) return
    app.store.errors = null
    const records = app.pb.collection(collection), was = data.record, typed = shown()
    data.saving = true
    try {
      const sent = { ...send(data, was, editor), body: JSON.parse(data.body), status: status ?? was?.status ?? 'draft' }
      const saved = was ? await records.update(was.id, { ...sent, if_updated: was.updated }, quiet) : await records.create(sent, quiet)
      data.record = saved
      app.store.title = heading = saved.title
      // what the server filled in is shown, and what was typed while it saved stays
      const more = shown() !== typed
      if (!more) Object.assign(data, values(saved, editor), { body: data.body })
      before = more ? '' : shown()
      if (!was) {
        // the new record has an address of its own now. This is the same form, so the router isn't told.
        history.replaceState(null, '', `#/${collection}/${saved.id}`)
      }
      return { saved, was }
    } catch (err) {
      if (err.status === 404 && was) {
        data.record = null // so the next save adds it again
        history.replaceState(null, '', `#/${collection}/new`)
        app.toasts.error(`This ${kind} is gone. What you typed is still here: save it to add it as a new ${kind}.`)
      } else fail(err)
    } finally {
      data.saving = false
    }
  }
  const press = async (status) => {
    if (home && home() === data.record?.id && status === 'draft') {
      return confirm("This is the home page. As a draft it's off the site, and visitors to the home page get the blog instead.", async () => {
        const done = await save(status)
        if (done) await app.pb.collection('site').update('pocketpresssite', { home: '' }, quiet).then(() => app.toasts.success('Back to draft. The home page is the blog now.'), fail)
      }, 'Back to draft')
    }
    const done = await save(status)
    if (done) app.toasts.success(said(done.saved, done.was))
  }
  const preview = async () => {
    const tab = window.open('', '_blank') // now, while it's still an answer to the click
    const done = mine() || !data.record ? await save() : true
    const at = done && await app.pb.collection(collection).getOne(data.record.id, { with: 'preview', ...quiet }).catch(fail)
    if (!at) return tab?.close()
    if (tab) tab.location = at.preview
    else app.toasts.info('Saved. Your browser stopped the preview from opening: allow pop-ups for this site, then try again.')
  }
  const remove = () => confirm(`Delete "${data.record.title}"? ` + (home?.() === data.record.id ? "It's the home page: visitors will get the blog there instead. " : data.record.status === 'published' ? 'Links to it will stop working. ' : '') + "This can't be undone.", async () => {
    try {
      await app.pb.collection(collection).delete(data.record.id, quiet)
    } catch (err) {
      return fail(err)
    }
    unsaved = null
    app.toasts.success(`Deleted "${data.record.title}".`)
    location.hash = within[1]
  })

  const words = t.textarea({ name: 'body', 'html-data-press-editor': kind, 'html-aria-label': 'Text', hidden: true })
  words.value = data.body
  words.addEventListener('input', () => (data.body = words.value))
  // the editor changes a few details of what it loads, which nobody typed
  const start = () => {
    off = [editor.mount(words), ...[...form.querySelectorAll('input[data-press-image]')].map((input) => editor.cover(input))]
  }
  const actions = [
    () => data.record ? badge(data.record) : null,
    () => data.record && stateOf(data.record) === 'published' ? link('See it on the site', look(data.record), { className: 'secondary', ...outside }, 'ri-external-link-line') : null,
    () => data.record ? button('Delete', { className: 'transparent danger', onclick: remove }, 'ri-delete-bin-7-line') : null,
  ]
  return layout({
    here: me.here, title: record?.title ?? `New ${kind}`, within, wide: true, actions,
    onunmount: () => {
      if (unsaved === mine) unsaved = null
      for (const stop of off ?? []) stop?.()
    },
  },
  form = t.form({
    className: 'press-writing', autocomplete: 'off', noValidate: true,
    onmount: start,
    onsubmit: (e) => { e.preventDefault(); press() },
    onkeydown: (e) => {
      if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== 's') return
      e.preventDefault()
      press()
    },
  },
    t.div({ className: 'press-cols' },
      t.div({ className: 'press-main' }, text(data, 'title', 'Title', '', { maxLength: 200, className: 'press-title' }), t.div({ className: 'field press-words' }, words)),
      t.div({ className: 'press-beside' }, ...beside(data))),
    t.div({ className: 'press-buttons' }, () => [
      ...buttons(data.record).map(([label, status, primary]) => button(label, { className: primary ? '' : 'secondary', disabled: () => data.saving, onclick: () => press(status) })),
      button(data.record?.status === 'published' ? 'Update and preview' : 'Save and preview', { className: 'transparent', disabled: () => data.saving, onclick: preview }, 'ri-eye-line'),
    ])))
}

const cover = (data) => field('Cover picture', (id) => {
  const input = t.input({ id, name: 'cover', type: 'text', 'html-data-press-image': true })
  input.value = data.cover
  input.addEventListener('input', () => (data.cover = input.value))
  return input
})

page('#/posts/{id}', async (me, route) => {
  const within = ['Posts', '#/posts'], p = await find('posts', route.params.id)
  if (p === missing) return gone(me, within)
  if (p && !mayEdit(me, p)) return reading(me, p, within)
  const people = me.all ? await app.pb.collection('staff').getFullList({ sort: 'name', fields: 'id,name', ...quiet }) : []
  const date = (d) => (d ? d.slice(0, 16).replace(' ', 'T') : '')
  return writing({
    me, record: p, collection: 'posts', kind: 'post', within,
    values: (r, { excerptOf }) => ({
      title: r?.title ?? '', slug: r?.slug ?? '', cover: r?.cover ?? '', cover_alt: r?.cover_alt ?? '', author: r ? r.author : me.staff ? me.id : '',
      excerpt: !r || r.excerpt === excerptOf(r.body) ? '' : r.excerpt, // one made from the text goes on following it
      comments_closed: !!r?.comments_closed, published_at: date(r?.published_at), body: bodyText(r?.body),
    }),
    send: (v, was) => ({
      title: v.title.trim(), slug: v.slug.trim(), cover: v.cover, cover_alt: v.cover_alt, excerpt: v.excerpt.trim(), comments_closed: v.comments_closed, author: v.author,
      // the input has no seconds: the saved date stays as it is unless another was typed
      ...(me.publishes && v.published_at !== date(was?.published_at) && { published_at: v.published_at ? v.published_at.replace('T', ' ') + ':00.000Z' : '' }),
    }),
    beside: (data) => [
      me.publishes ? field('Publish date (UTC)', (id) => t.input({ id, name: 'published_at', type: 'datetime-local', value: () => data.published_at, onchange: (e) => (data.published_at = e.target.value) }), "Left empty, it's when you publish. A date in the future schedules it.") : null,
      me.all ? choice(data, 'author', 'Author', people.map((s) => ({ value: s.id, label: s.name })), 'No author') : null,
      cover(data),
      text(data, 'cover_alt', 'What the cover shows', "For readers who can't see it.", { maxLength: 300 }),
      area(data, 'excerpt', 'Excerpt', "Shown in lists of posts. Left empty, it's the start of the text.", { maxLength: 400 }),
      text(data, 'slug', 'Address', "After /blog/. Left empty, it's made from the title.", { maxLength: 120, autocapitalize: 'off', spellcheck: false }),
      toggle(data, 'comments_closed', 'Close comments', 'The ones it has stay on the page.'),
    ],
    buttons: (r) => r?.status === 'published' ? [['Update', 'published', true], ['Back to draft', 'draft']]
      : me.publishes ? [['Save'], ['Publish', 'published', true], ...(r?.status === 'review' ? [['Back to draft', 'draft']] : [])]
        : r?.status === 'review' ? [['Save', 'review', true], ['Back to draft', 'draft']] : [['Save draft', 'draft'], ['Send for review', 'review', true]],
    said: (r, was) => {
      const state = stateOf(r)
      if (state === 'scheduled') return `Scheduled for ${minute(r.published_at)}.`
      if (state === 'published') return was?.status === 'published' ? 'Updated.' : 'Published.'
      if (was?.status === 'published') return "Back to draft. It's no longer on the site."
      return state === 'review' && was?.status !== 'review' ? 'Sent for review.' : 'Saved.'
    },
    look: (r) => '/blog/' + r.slug,
  })
})

/** A post for an account that can't change it. */
function reading(me, p, within) {
  const words = (node) => (node.type === 'text' ? node.text : (node.content ?? []).map(words).join(''))
  const own = me.all || p.author === me.id
  return layout({ here: me.here, title: p.title, within, actions: [badge(p), stateOf(p) === 'published' ? link('See it on the site', '/blog/' + p.slug, { className: 'secondary', ...outside }, 'ri-external-link-line') : null] },
    t.div({ className: 'alert info m-b-base' }, own ? "You can't change a post once it's published or scheduled." : "This is someone else's post, so you can't change it."),
    t.article({ className: 'press-reading' }, p.cover ? t.img({ src: p.cover, alt: p.cover_alt }) : null, ...(p.body?.content ?? []).map(words).filter(Boolean).map((words) => t.p({}, words))))
}

page('#/pages/{id}', async (me, route) => {
  const p = await find('pages', route.params.id)
  if (p === missing) return gone(me, ['Pages', '#/pages'])
  const home = await homeOf(), last = p ? 0 : (await app.pb.send('/api/pocketpress/site', quiet)).menu.length * 10 + 10
  return writing({
    me, record: p, collection: 'pages', kind: 'page', within: ['Pages', '#/pages'], home: () => home,
    values: (r) => ({
      title: r?.title ?? '', slug: r?.slug ?? '', description: r?.description ?? '', show_title: r?.show_title ?? true, in_nav: r?.in_nav ?? false,
      nav_label: r?.nav_label ?? '', body: bodyText(r?.body),
    }),
    send: (v, was) => ({ title: v.title.trim(), slug: v.slug.trim(), description: v.description.trim(), show_title: v.show_title, in_nav: v.in_nav, nav_label: v.nav_label.trim(), ...(!was && { nav_order: last }) }),
    beside: (data) => [
      text(data, 'slug', 'Address', "After the site's own address. Left empty, it's made from the title.", { maxLength: 120, autocapitalize: 'off', spellcheck: false }),
      area(data, 'description', 'Description', 'For search engines and shared links.', { maxLength: 400 }),
      toggle(data, 'show_title', 'Show the title', 'Off for a page that starts with a heading of its own.'),
      toggle(data, 'in_nav', 'In the menu', 'Its place is under Menu.'),
      () => data.in_nav ? text(data, 'nav_label', 'Name in the menu', "Left empty, it's the title.", { maxLength: 40 }) : null,
    ],
    buttons: (r) => r?.status === 'published' ? [['Update', 'published', true], ['Back to draft', 'draft']] : [['Save', 'draft'], ['Publish', 'published', true]],
    said: (r, was) => (r.status === 'published' ? (was?.status === 'published' ? 'Updated.' : 'Published.') : was?.status === 'published' ? "Back to draft. It's no longer on the site." : 'Saved.'),
    look: (r) => addressOf(r, home),
  })
})

// ---- pictures ----

async function media(me) {
  const { picture, upload } = await loadEditor()
  const data = list('media', () => ({ sort: '-created,-id' })), state = store({ said: '' })
  data.more()
  const input = t.input({ type: 'file', multiple: true, hidden: true, accept: 'image/jpeg,image/png,image/webp,image/gif', onchange: async () => {
    const files = [...input.files], problems = []
    for (const [i, f] of files.entries()) {
      state.said = `Uploading ${i + 1} of ${files.length}…`
      await upload(f).catch((err) => problems.push(err.message))
    }
    input.value = state.said = ''
    if (files.length > problems.length) app.toasts.success(files.length - problems.length === 1 ? 'Uploaded.' : `${files.length - problems.length} pictures uploaded.`)
    for (const problem of problems) app.toasts.error(problem)
    data.more(true)
  } })
  return layout({ here: me.here, title: 'Media', wide: true, actions: [() => state.said ? t.span({ className: 'txt-hint' }, state.said) : null, button('Upload pictures', { disabled: () => !!state.said, onclick: () => input.click() }, 'ri-upload-cloud-line'), input] },
    () => data.rows.length ? t.ul({ className: 'press-media' }, ...data.rows.map((m) => t.li({},
      t.button({ type: 'button', ariaLabel: m.alt || 'Picture without alt text', onclick: () => openPicture(me, picture(m), () => data.more(true)) }, t.img({ src: picture(m).thumb, alt: '', loading: 'lazy' })),
      t.small({}, m.alt || 'No alt text')))) : data.loading ? spinner() : t.p({ className: 'txt-center txt-hint' }, 'No pictures yet.'),
    showMore(data))
}
page('#/media', media)

function openPicture(me, m, done) {
  const mine = me.all || me.pages || m.by === me.id, data = store({ alt: m.alt, saving: false }), id = 'press_picture'
  const close = () => app.modals.close(modal, true)
  const save = async (e) => {
    e.preventDefault()
    data.saving = true
    try {
      await app.pb.collection('media').update(m.id, { alt: data.alt }, quiet)
      app.toasts.success('Saved.')
      close()
      done()
    } catch (err) {
      fail(err)
    }
    data.saving = false
  }
  const remove = async () => {
    const name = m.src.split('/').pop(), used = (where) => ({ filter: app.pb.filter(where, { name }), fields: 'title', skipTotal: true, ...quiet })
    const found = await Promise.all([
      app.pb.collection('posts').getList(1, 20, used('cover ~ {:name} || body ~ {:name}')), app.pb.collection('pages').getList(1, 20, used('body ~ {:name}')),
    ]).catch(fail)
    if (!found) return
    const titles = found.flatMap((f) => f.items.map((r) => `"${r.title}"`))
    confirm((titles.length ? `This picture is in use in ${titles.join(', ')}. There will be no picture there. ` : "No post or page that you can see uses this picture. ") + "Delete it? This can't be undone.", async () => {
      try {
        await app.pb.collection('media').delete(m.id, quiet)
      } catch (err) {
        return fail(err)
      }
      app.toasts.success('Deleted.')
      close()
      done()
    })
  }
  const modal = t.div({ pbEvent: 'pressPicture', className: 'modal', onafterclose: (el) => el?.remove() },
    t.header({ className: 'modal-header' }, t.h6({}, 'Picture'), mine ? button('Delete', { className: 'sm transparent danger m-l-auto', onclick: remove }, 'ri-delete-bin-7-line') : null),
    t.form({ id, className: 'modal-content press-one', onsubmit: save },
      t.img({ src: m.src, alt: m.alt }),
      t.p({ className: 'txt-hint txt-code' }, m.src, ' ', app.components.copyButton(m.src)),
      mine ? text(data, 'alt', 'Alt text', "What the picture shows, for people who can't see it. New places it's used in start with this text.", { maxLength: 300 })
        : t.p({}, m.alt || 'No alt text', muted('Someone else uploaded this picture. You can use it, but not change it.'))),
    t.footer({ className: 'modal-footer' }, button('Close', { className: 'transparent m-r-auto', onclick: close }), mine ? t.button({ type: 'submit', 'html-form': id, className: 'btn expanded', disabled: () => data.saving }, txt('Save')) : null))
  document.body.append(modal)
  app.modals.open(modal)
}

// ---- comments ----

page('#/comments', (me) => {
  const READERS = '/api/pocketpress/readers'
  const data = store({ show: 'waiting', rows: [], page: 1, last: 1, waiting: 0, readers: {}, blocked: [], kept: [], notices: [], loading: true })
  const load = async () => {
    data.loading = true
    try {
      const comments = app.pb.collection('comments'), blocked = data.show === 'blocked'
      const [found, waiting] = await Promise.all([
        blocked ? { items: [], totalPages: 1 } : comments.getList(data.page, 30, { filter: `state = "${data.show}"`, sort: data.show === 'waiting' ? 'created,id' : '-created,-id', expand: 'post,staff', ...quiet }),
        comments.getList(1, 1, { filter: 'state = "waiting"', fields: 'id', ...quiet }),
      ])
      const ids = [...new Set(found.items.map((c) => c.reader).filter(Boolean))].join(',')
      Object.assign(data, await app.pb.send(READERS, { query: { ids }, ...quiet }), { rows: found.items, last: found.totalPages, waiting: waiting.totalItems })
    } catch (err) {
      fail(err)
    }
    data.loading = false
  }
  const act = async (doing, said) => {
    try {
      await doing()
      app.toasts.success(said)
    } catch (err) {
      fail(err)
    }
    load()
  }
  const show = (c, state) => act(() => app.pb.collection('comments').update(c.id, { state }, quiet), state === 'shown' ? "It's on the site." : "It's off the site.")
  const reader = (action, id, said) => act(() => app.pb.send(READERS, { method: 'POST', body: { action, id }, ...quiet }), said)
  const tab = (value, label) => t.button({ type: 'button', className: () => `btn sm ${data.show === value ? 'secondary' : 'transparent'}`, 'html-aria-pressed': () => String(data.show === value), onclick: () => { Object.assign(data, { show: value, page: 1, rows: [] }); load() } },
    txt(() => (value === 'waiting' && data.waiting ? `${label} (${data.waiting})` : label)))
  load()

  const comment = (c) => {
    const by = c.reader ? data.readers[c.reader] ?? { name: 'Reader' } : { name: c.expand?.staff?.name ?? 'Staff', staff: true }
    return t.li({},
      t.p({ className: 'press-comment' }, c.body),
      muted(by.name, by.staff ? ' (staff)' : by.blocked ? ' (blocked)' : '', ', ', minute(c.created), ', on ', c.expand?.post ? t.a({ href: `/blog/${c.expand.post.slug}#comment-${c.id}`, ...outside }, c.expand.post.title) : 'a post'),
      t.div({ className: 'press-do' },
        c.state !== 'shown' ? button(c.state === 'waiting' ? 'Approve' : 'Show', { className: 'sm ' + (c.state === 'waiting' ? '' : 'secondary'), onclick: () => show(c, 'shown') }, 'ri-check-line') : null,
        c.state !== 'hidden' ? button('Hide', { className: 'sm secondary', onclick: () => show(c, 'hidden') }, 'ri-eye-off-line') : null,
        c.reader && !by.blocked ? button('Block reader', { className: 'sm transparent danger', onclick: () => confirm(`Block ${by.name}? They can still sign in, but not comment, and the comments they wrote come off the site.`, () => reader('block', c.reader, `${by.name} is blocked.`), 'Block') }, 'ri-user-forbid-line') : null,
        button('Delete', { className: 'sm transparent danger', onclick: () => confirm("Delete this comment? This can't be undone.", () => act(() => app.pb.collection('comments').delete(c.id, quiet), 'Deleted.')) }, 'ri-delete-bin-7-line')))
  }
  const empty = { waiting: "Nothing is waiting. A reader's first comment waits here until you approve it.", shown: 'No comments on the site yet.', hidden: 'No hidden comments.', blocked: 'Nobody is blocked.' }
  const blocked = () => [
    ...data.blocked.map((r) => t.li({}, t.p({}, r.name), t.div({ className: 'press-do' }, button('Unblock', { className: 'sm secondary', onclick: () => reader('unblock', r.id, 'They can comment again. Their comments stay hidden until you show them.') }, 'ri-user-follow-line')))),
    ...data.kept.map((k) => t.li({}, t.p({}, `Deleted their account, ${minute(k.created)}.`), muted('A new one with the same address starts blocked.'), t.div({ className: 'press-do' }, button('Unblock', { className: 'sm secondary', onclick: () => reader('forget', k.id, 'A new account for that address can comment.') }, 'ri-user-follow-line')))),
  ]
  const turn = (by, label) => button(label, { className: 'sm secondary', onclick: () => { data.page += by; load() } })
  return layout({ here: me.here, title: 'Comments', wide: true },
    () => data.notices.map((n) => t.div({ className: `alert m-b-sm ${n.kind}` }, t.strong({}, n.title), '. ', n.text)),
    t.div({ className: 'flex flex-wrap gap-5 m-b-sm' }, tab('waiting', 'Waiting'), tab('shown', 'Shown'), tab('hidden', 'Hidden'), tab('blocked', 'Blocked readers')),
    () => {
      const rows = data.show === 'blocked' ? blocked() : data.rows.map(comment)
      return rows.length ? t.ul({ className: 'press-comments' }, ...rows) : data.loading ? spinner() : t.p({ className: 'txt-center txt-hint p-base' }, empty[data.show])
    },
    () => data.last > 1 ? t.div({ className: 'flex gap-5 m-t-sm' }, data.page > 1 ? turn(-1, 'Back') : null, t.span({ className: 'txt-hint' }, `${data.page} of ${data.last}`), data.page < data.last ? turn(1, 'Next') : null) : null)
})

// ---- the menu and the site ----

page('#/site/menu', async (me) => {
  const data = store({ items: [], saving: false })
  let before
  const print = () => JSON.stringify(data.items), mine = (unsaved = () => print() !== before)
  const load = async () => {
    const [site, pages] = await Promise.all([
      app.pb.collection('site').getOne('pocketpresssite', quiet),
      app.pb.collection('pages').getFullList({ filter: 'status = "published"', fields: 'id,title,slug,in_nav,nav_label,nav_order', ...quiet }),
    ])
    const items = pages.map((p) => ({ id: p.id, title: p.title, address: addressOf({ ...p, status: 'published' }, site.home), label: p.nav_label, shown: p.in_nav, order: p.nav_order }))
    items.push({ id: 'blog', title: 'Blog', address: site.home ? '/blog' : '/', label: site.blog_label, shown: site.blog_in_nav, order: site.blog_order })
    const name = (i) => (i.id === 'blog' ? i.label : i.title)
    data.items = items.sort((a, b) => b.shown - a.shown || (a.shown ? a.order - b.order : 0) || (name(a) < name(b) ? -1 : 1))
    before = print()
  }
  await load()
  const shown = () => data.items.filter((i) => i.shown)
  const change = (id, values) => (data.items = data.items.map((i) => (i.id === id ? { ...i, ...values } : i)))
  const show = (item, on) => {
    const rest = data.items.filter((i) => i.id !== item.id), last = rest.filter((i) => i.shown).length
    data.items = [...rest.slice(0, last), { ...item, shown: on }, ...rest.slice(last)] // after the ones that are shown
  }
  const move = (item, by) => {
    const items = [...data.items], from = items.findIndex((i) => i.id === item.id)
    ;[items[from], items[from + by]] = [items[from + by], items[from]]
    data.items = items
  }
  const save = async (e) => {
    e.preventDefault()
    if (data.saving) return
    data.saving = true
    try {
      await app.pb.send('/api/pocketpress/menu', { method: 'PUT', body: { items: shown().map((i) => ({ page: i.id, label: i.label })) }, ...quiet })
      app.toasts.success('Saved.')
      await load()
    } catch (err) {
      fail(err)
    }
    data.saving = false
  }
  return layout({ here: me.here, title: 'Menu', onunmount: () => { if (unsaved === mine) unsaved = null } },
    t.p({ className: 'txt-hint' }, "The links at the top of every page of the site. Drafts aren't here: publish a page to put it in the menu."),
    t.form({ onsubmit: save },
      t.ul({ className: 'press-order' }, () => data.items.map((i, n) => t.li({ rid: i.id },
        t.div({ className: 'press-order-page' }, t.span({ className: 'txt-bold' }, i.title), muted(i.address)),
        t.div({ className: 'field' }, t.input({ type: 'text', ariaLabel: `Name of ${i.title} in the menu`, maxLength: 40, placeholder: i.title, value: i.label, disabled: !i.shown, onchange: (e) => change(i.id, { label: e.target.value.trim() }) })),
        t.div({ className: 'field press-shown' }, t.input({ id: 'press_show_' + i.id, type: 'checkbox', className: 'switch', checked: i.shown, onchange: (e) => show(i, e.target.checked) }), t.label({ htmlFor: 'press_show_' + i.id }, txt('Show'))),
        t.button({ type: 'button', className: 'btn sm circle transparent', title: `Move ${i.title} up`, disabled: !i.shown || n === 0, onclick: () => move(i, -1) }, icon('ri-arrow-up-line')),
        t.button({ type: 'button', className: 'btn sm circle transparent', title: `Move ${i.title} down`, disabled: !i.shown || n >= shown().length - 1, onclick: () => move(i, 1) }, icon('ri-arrow-down-line'))))),
      t.div({ className: 'press-buttons' }, t.button({ type: 'submit', className: 'btn expanded', disabled: () => data.saving }, txt('Save')))))
})

page('#/site', async (me) => {
  const keys = ['name', 'tagline', 'home', 'theme', 'footer', 'comments'], pick = (r) => Object.fromEntries(keys.map((key) => [key, r[key]]))
  const [site, pages] = await Promise.all([
    app.pb.collection('site').getOne('pocketpresssite', quiet), app.pb.collection('pages').getFullList({ filter: 'status = "published"', sort: 'title', fields: 'id,title', ...quiet }),
  ])
  const data = store(pick(site)), state = store({ saving: false })
  let before = JSON.stringify(pick(data))
  const mine = (unsaved = () => JSON.stringify(pick(data)) !== before)
  const save = async (e) => {
    e.preventDefault()
    state.saving = true
    app.store.errors = null
    try {
      Object.assign(data, pick(await app.pb.collection('site').update('pocketpresssite', pick(data), quiet)))
      before = JSON.stringify(pick(data))
      app.toasts.success('Saved.')
    } catch (err) {
      fail(err)
    }
    state.saving = false
  }
  const theme = (value, name, about) => t.label({ className: () => `press-theme ${data.theme === value ? 'on' : ''}` },
    t.input({ type: 'radio', name: 'theme', value, checked: () => data.theme === value, onchange: () => (data.theme = value) }),
    t.span({ className: 'press-look ' + value, ariaHidden: true }), t.span({}, name, muted(about)))
  return layout({ here: me.here, title: 'Site', actions: [link('See the site', '/', { className: 'secondary', ...outside }, 'ri-external-link-line')], onunmount: () => { if (unsaved === mine) unsaved = null } },
    t.form({ onsubmit: save },
      text(data, 'name', 'Name', '', { maxLength: 80, required: true }),
      text(data, 'tagline', 'Tagline', 'A line under the name.', { maxLength: 200 }),
      choice(data, 'home', 'Home page', pages.map((p) => ({ value: p.id, label: p.title })), 'The blog', 'What visitors see first. Only published pages are here.'),
      t.fieldset({ className: 'press-themes' }, t.legend({}, 'Theme'), theme('paper', 'Paper', 'Warm, with serif letters'), theme('ink', 'Ink', 'Black and white, with straight edges'), theme('bright', 'Bright', 'Colorful and rounded')),
      text(data, 'footer', 'Footer', 'At the foot of every page.', { maxLength: 300 }),
      toggle(data, 'comments', 'Comments', 'Readers make an account and comment on posts. Turned off, no post shows its comments.'),
      t.div({ className: 'press-buttons' }, t.button({ type: 'submit', className: 'btn expanded', disabled: () => state.saving }, txt('Save')))))
})
