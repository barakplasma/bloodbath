<% const ui = require('ui'), { date } = require('api'), { stateBadge } = require('../posts/_private/press'), { addressOf } = require('./_private/page'), { q, status, rows, home } = data
const add = ui.button({ label: 'New page', icon: 'plus', primary: true, href: '/_/pages/new' }), looking = q || status
-%>
<% if (rows.length || looking) { -%>
<% slot('actions', () => { %><%- add %><% }) -%>
<%- ui.toolbar(ui.search({ value: q, label: 'Search pages', clear: '/_/pages/' },
  ui.select({ name: 'status', 'aria-label': 'Status', value: status, options: [{ value: '', label: 'Any status' }, { value: 'draft', label: 'Draft' }, { value: 'published', label: 'Published' }] }))) %>
<% } -%>
<%- ui.table({
  columns: ['Page', 'Status', 'In the menu', { label: 'Edited', nowrap: true }, { label: 'More', end: true, unseen: true }],
  rows: rows.map((p) => [
    [ui.link(p.title, '/_/pages/' + p.id), p.id === home ? [' ', ui.badge('Home page', 'info')] : '', ui.html('<br>'), ui.muted(addressOf(p, home))],
    stateBadge(p), p.in_nav ? p.nav_label || 'Yes' : 'No', date(p.updated).slice(0, 10),
    ui.menu({ title: 'More for ' + p.title },
      p.status === 'published' ? ui.button({ label: 'See it on the site', icon: 'external-link', href: addressOf(p, home), target: '_blank' }) : ui.button({ label: 'Preview', icon: 'eye', href: `/_/pages/${p.id}/preview`, target: '_blank' }),
      ui.button({ label: 'Delete', icon: 'trash-2', danger: true, href: `/_/pages/${p.id}/delete`, 'data-panel': 'small' })),
  ]),
  empty: looking ? ui.empty({ title: 'No pages match.', icon: 'search-x' }, ui.button({ label: 'Show every page', href: '/_/pages/' }))
    : ui.empty({ title: 'No pages yet.', text: 'Pages are for what stays the same, such as About or Contact.', icon: 'files' }, add),
}) %>
<%- include('pager', { page: data.page, last: data.last }) %>
