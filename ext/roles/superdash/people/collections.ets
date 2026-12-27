<% const ui = require('ui'), { listOf } = require('../_private/people'), { cols, locked } = data -%>
<%- include('problem') %>
<p>Turning roles on adds a field called <code>roles</code> to the collection. Nobody gets a role until you give them one, and only superusers can.</p>
<% if (locked) { %><%- ui.notice('info', "Collections can't be changed here now. ", ui.link('Settings', '/_/application'), ' has the switch for that.') %><% } -%>
<%- ui.table({
  columns: ['Collection of accounts', { label: 'Roles', end: true }],
  rows: cols.map((c) => [
    c.on ? ui.link(c.name, listOf(c.name)) : c.name,
    c.on ? ui.badge('On', 'ok') : c.taken ? ui.muted('It has another field called roles') : locked ? ui.muted('Off')
      : ui.form({ method: 'post' }, ui.button({ label: 'Turn on roles', name: 'collection', value: c.name, 'aria-label': 'Turn on roles for ' + c.name })),
  ]),
  empty: ui.empty({ title: 'This app has no collection of accounts', text: 'Add an auth collection first, such as staff.', icon: 'users' }, ui.button({ label: 'Collections', href: '/_/collections' })),
}) %>
