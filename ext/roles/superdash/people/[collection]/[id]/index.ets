<% const ui = require('ui'), { listOf } = require('../../../_private/people'), { c, who, errors } = data -%>
<link rel="stylesheet" href="<%= asset('/roles/roles.css') %>">
<% slot('actions', () => { -%>
<%- ui.menu({ title: 'More' }, ui.button({ label: 'Open the record', icon: 'file-text', href: `/_/collections/${encodeURIComponent(c.name)}/records/${who.id}` })) %>
<% }) -%>
<%- include('signin', { c }) %>
<%- include('problem') %>
<p><% if (who.name) { %><%= who.name %>, an<% } else { %>An<% } %> account in <%= c.name %>. Changes apply at once.</p>
<form method="post" class="settings" data-unsaved>
<input type="hidden" name="was" value="<%= data.was %>">
<%- include('choose', { value: data.value, error: errors.roles }) %>
<%- ui.buttons(data.roles.length ? ui.button({ label: 'Save', primary: true }) : '', ui.button({ label: 'Cancel', href: listOf(c.name), 'data-back': true })) %>
</form>
