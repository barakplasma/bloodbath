<% const ui = require('ui'), { count } = require('api'), { nameOf } = require('../_private/roles'), { called, listOf, people } = require('../_private/people')
const { cols, c, roles, q, role } = data
const more = ui.button({ label: 'Collections with roles', icon: 'table-2', href: people + '/collections', 'data-panel': true })
const add = () => ui.button({ label: 'Add person', icon: 'plus', primary: true, href: `${people}/new?collection=${encodeURIComponent(c.name)}`, 'data-panel': true })
-%>
<link rel="stylesheet" href="<%= asset('/roles/roles.css') %>">
<% if (!cols.length) { -%>
<%- ui.empty({ title: 'No collection has roles yet', text: 'People sign in with accounts, which a collection holds. Choose the one whose accounts should have roles.', icon: 'users' },
  ui.button({ label: 'Choose a collection', primary: true, href: people + '/collections', 'data-panel': true })) %>
<% } else { -%>
<% slot('actions', () => { %><%- add() %><%- ui.menu({ title: 'More' }, more) %><% }) -%>
<%- include('signin', { c }) %>
<% if (data.found.length || q || role) { -%>
<%- ui.toolbar(ui.search({ value: q, label: data.byName ? 'Search emails and names' : 'Search emails', clear: listOf(c.name) + (role ? '&role=' + role : ''), fields: { collection: c.name } },
  roles.length ? ui.select({ name: 'role', 'aria-label': 'Role', value: role, options: [{ value: '', label: 'Every role' }, ...roles.map((r) => ({ value: r.id, label: nameOf(r) }))] }) : '')) %>
<p><small><%= count(data.total, 'person', 'people') %> in <%= c.name %></small></p>
<% } -%>
<%- ui.table({
  class: 'people',
  columns: ['Person', 'Roles', { label: 'More', end: true, unseen: true }],
  rows: data.found.map((p) => {
    const has = roles.filter((r) => p.roles.includes(r.id)), at = `${people}/${encodeURIComponent(c.name)}/${p.id}`
    return [
      [ui.link(called(p), at, { 'data-panel': true }), data.byName && p.name && p.name !== called(p) ? [ui.html('<br>'), ui.muted(p.name)] : ''],
      has.length ? has.map((r) => [ui.badge(nameOf(r)), ' ']) : ui.muted('No role'),
      ui.menu({ title: 'More for ' + called(p) },
        ui.button({ label: 'Change roles', icon: 'pencil', href: at, 'data-panel': true }),
        ui.button({ label: 'Open the record', icon: 'file-text', href: `/_/collections/${encodeURIComponent(c.name)}/records/${p.id}` })),
    ]
  }),
  empty: q || role ? ui.empty({ title: 'Nobody matches', icon: 'users' }, ui.button({ label: 'Show everyone', href: listOf(c.name) }))
    : ui.empty({ title: 'No people yet', text: `Nobody has an account in ${c.name}. Add someone with an email, a password and a role.`, icon: 'users' }, add()),
}) %>
<%- include('pager', { page: data.page, last: data.last }) %>
<% } -%>
