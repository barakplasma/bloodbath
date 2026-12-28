<%
const { date, num, size } = require('api'), ui = require('ui'), { above, href, join } = require('./_private/files')
const { list, after } = data, here = list.path, inData = !list.open && here !== ''
const icons = { folder: 'folder', file: 'file', link: 'link', other: 'file' }
const name = (e, path) => {
  const label = [ui.icon(icons[e.kind]), ' ', e.name]
  if (e.list) return ui.link(label, href(path))
  if (e.open && e.kind === 'file') return ui.link(label, href(path, 'view', path.startsWith('logs/') ? '#end' : ''), { 'data-panel': 'wide' })
  return label
}
-%>
<% if (list.open) slot('actions', () => { %><%- ui.button({ label: 'Download folder', icon: 'download', href: href(here, 'download') }) %><% }) -%>
<% if (here) { %><nav aria-label="Folder"><p><% for (const p of above(here)) { %><a href="<%= p.href %>"><%= p.label %></a> / <% } %><strong><%= here.split('/').at(-1) %></strong></p></nav>
<% } else { %><%- ui.lead("The app's folder on the server. Open or download its code and logs. The data folder shows names and sizes only.") %>
<% } -%>
<% if (inData) { %><%- ui.notice('info', "Files in here can't be opened or downloaded. To get the data, make a backup.") %><% } -%>
<form method="post" action="/_/files/download">
<%- ui.table({
  columns: ['Name', { label: 'Size', numeric: true }, { label: 'Modified (UTC)', nowrap: true }, { label: 'Download', end: true, unseen: true }],
  select: list.entries.some((e) => e.open) ? { name: 'path', all: 'Select all' } : undefined,
  rows: list.entries.map((e) => {
    const path = join(here, e.name)
    return { id: e.open ? path : undefined, cells: [
      name(e, path), e.kind === 'file' ? size(e.size ?? 0) : e.kind === 'link' ? ui.muted('Link') : '', date(e.modified),
      e.open ? ui.button({ icon: 'download', small: true, href: href(path, 'download'), title: 'Download ' + e.name }) : '',
    ] }
  }),
  empty: ui.empty({ title: 'This folder is empty.', icon: 'folder' }),
}) %>
<%- ui.selected(ui.button({ label: 'Download', icon: 'download' })) %>
</form>
<% if (after || list.next) { -%>
<nav class="pager" aria-label="Pages of this folder">
<span><%= num(list.total) %> in this folder</span>
<% if (after) { %><a href="<%= href(here) %>">First page</a><% } -%>
<% if (list.next) { %><a href="<%= href(here, '', (here ? '&' : '?') + 'after=' + encodeURIComponent(list.next)) %>" rel="next">Next page<%- ui.icon('chevron-right') %></a><% } -%>
</nav>
<% } -%>
