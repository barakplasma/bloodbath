<% const ui = require('ui'), { num } = require('api'), { nameOf } = require('./_private/roles'), { roles, cols } = data
const add = () => ui.button({ label: 'Add role', icon: 'plus', primary: true, href: '/_/roles/new', 'data-panel': true })
const total = (r) => r.held.reduce((n, c) => n + c.n, 0)
-%>
<link rel="stylesheet" href="<%= asset('/roles/roles.css') %>">
<% slot('actions', () => { %><% if (roles.length) { %><%- add() %><% } %><% }) -%>
<%- ui.lead("A role is a set of scopes, which say what someone may do. ", data.scopes ? ['Scopes for a whole collection of accounts are in ', ui.link('Scopes', '/_/scopes'), '. '] : '', 'Superusers can do everything without a role.') %>
<% if (roles.length && !cols.length) { -%>
<%- ui.notice('info', "Nobody can have a role yet, because no collection of accounts has roles turned on. ", ui.link('Choose a collection', '/_/roles/people/collections', { 'data-panel': true })) %>
<% } -%>
<%- ui.table({
  class: 'roles',
  columns: ['Role', 'May do', { label: 'People', numeric: true }, { label: 'More', end: true, unseen: true }],
  rows: roles.map((r) => [
    [ui.link(nameOf(r), '/_/roles/' + r.id, { 'data-panel': true }), r.description ? [ui.html('<br>'), ui.muted(r.description)] : ''],
    r.may.length ? r.may.map((p, i) => [i ? ', ' : '', nameOf(p), p.inUse ? '' : [' ', ui.muted('(not in use)')]]) : ui.muted('Nothing yet'),
    total(r) ? ui.link(num(total(r)), `/_/roles/people?collection=${encodeURIComponent(r.held[0].name)}&role=${r.id}`, { 'aria-label': `${num(total(r))} with the role ${nameOf(r)}` }) : '0',
    ui.menu({ title: 'More for ' + nameOf(r) },
      ui.button({ label: 'Edit', icon: 'pencil', href: '/_/roles/' + r.id, 'data-panel': true }),
      ui.button({ label: 'Delete', icon: 'trash-2', danger: true, href: `/_/roles/${r.id}/delete`, 'data-panel': 'small' })),
  ]),
  empty: ui.empty({ title: 'No roles yet', text: 'Add one, such as Editor, choose what it allows, and give it to people.', icon: 'users' }, add()),
}) %>
