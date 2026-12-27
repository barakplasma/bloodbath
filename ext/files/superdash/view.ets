<% const { date, size } = require('api'), ui = require('ui'), { href } = require('./_private/files'), { file, path, log } = data -%>
<% slot('actions', () => { %><% if (log) { %><%- ui.button({ label: 'Reload', icon: 'refresh-cw', href: href(path, 'view', '&at=' + Date.now() + '#end') }) %><% } %><%- ui.button({ label: 'Download', icon: 'download', href: href(path, 'download') }) %><% }) -%>
<% if (!file) { -%>
<%- ui.empty({ title: "This isn't a text file.", text: 'You can download it.', icon: 'file' }) %>
<% } else { const end = file.next ?? file.size, whole = file.offset === 0 && !file.next -%>
<p><small><%= size(file.size) %>, changed <%= date(file.modified) %> UTC<% if (!whole) { %>. Shown: <%= size(file.offset) %> to <%= size(end) %><% } %></small></p>
<% if (file.text) { %><%- ui.code(file.text, { id: 'text' }) %><span id="end"></span><% } else { %><%- ui.empty({ title: 'The file is empty.', icon: 'file' }) %><% } -%>
<% if (!whole) { -%>
<%- ui.buttons(
  file.offset > 0 ? ui.button({ label: 'Start of the file', href: href(path, 'view', '&from=0') }) : '',
  file.next ? ui.button({ label: 'Next part', href: href(path, 'view', '&from=' + file.next) }) : '') %>
<% } -%>
<% } -%>
