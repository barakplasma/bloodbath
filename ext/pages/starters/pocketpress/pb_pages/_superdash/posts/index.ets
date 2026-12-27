<% const ui = require('ui'), { date } = require('api'), { isPublic, mayEdit, stateAndDate } = require('./_private/press'), { me, q, status, show, mine, rows, states } = data
const add = ui.button({ label: 'Write a post', icon: 'plus', primary: true, href: '/_/posts/new' }), looking = q || status
-%>
<% if (rows.length || looking) { -%>
<% slot('actions', () => { %><%- add %><% }) -%>
<%- ui.toolbar(ui.search({ value: q, label: 'Search posts', clear: show ? '?show=all' : '/_/posts/', fields: { show } },
  states.length ? ui.select({ name: 'status', 'aria-label': 'Status', value: status, options: [{ value: '', label: 'Any status' }, ...states] }) : '')) %>
<% } -%>
<%- ui.table({
  columns: ['Post', 'Status', { label: 'Edited', nowrap: true }, { label: 'More', end: true, unseen: true }],
  rows: rows.map((p) => [
    [ui.link(p.title, '/_/posts/' + p.id), mine ? '' : [ui.html('<br>'), ui.muted(p.expand?.author?.name ?? 'No author')]],
    stateAndDate(p), date(p.updated).slice(0, 10),
    ui.menu({ title: 'More for ' + p.title },
      isPublic(p) ? ui.button({ label: 'See it on the site', icon: 'external-link', href: '/blog/' + p.slug, target: '_blank' }) : ui.button({ label: 'Preview', icon: 'eye', href: `/_/posts/${p.id}/preview`, target: '_blank' }),
      mayEdit(me, p) ? ui.button({ label: 'Delete', icon: 'trash-2', danger: true, href: `/_/posts/${p.id}/delete`, 'data-panel': 'small' }) : ''),
  ]),
  empty: looking ? ui.empty({ title: 'No posts match.', icon: 'search-x' }, ui.button({ label: 'Show every post', href: show ? '?show=all' : '/_/posts/' }))
    : show ? ui.empty({ title: 'Nothing is published yet.', icon: 'pen-line' })
    : ui.empty({ title: mine ? "You haven't written anything yet." : 'No posts yet.', text: me.publishes ? 'What you publish is on the blog.' : 'Write a draft and send it for review.', icon: 'pen-line' }, add),
}) %>
<%- include('pager', { page: data.page, last: data.last }) %>
