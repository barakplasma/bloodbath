<% const ui = require('ui'), { listOf } = require('../_private/people'), { c, values, errors } = data -%>
<link rel="stylesheet" href="<%= asset('/roles/roles.css') %>">
<%- include('signin', { c }) %>
<%- include('problem') %>
<% if (data.more.length) { -%>
<p>This form doesn't have those fields. <a href="/_/collections/<%= encodeURIComponent(c.name) %>/records/new" target="_blank">Add the person as a record instead</a>, then choose their roles here.</p>
<% } -%>
<form method="post" class="settings" data-unsaved>
<%- ui.input({ label: 'Email', name: 'email', type: 'email', value: values.email, error: errors.email, required: true, autocomplete: 'off', autofocus: true }) %>
<% if (data.byName) { %><%- ui.input({ label: 'Name', name: 'name', value: values.name, error: errors.name, autocomplete: 'off' }) %><% } -%>
<%- ui.secret({ label: 'Password', name: 'password', error: errors.password, required: true, placeholder: ' ', 'data-reveal': true, help: `At least ${data.min} characters. They sign in with it, so give it to them yourself: it isn't shown again.` }) %>
<% if (data.confirms) { %><%- ui.checkbox({ label: 'Count their email as confirmed', name: 'verified', checked: values.verified, help: `Only accounts with a confirmed email can sign in to ${c.name}.` }) %><% } -%>
<%- include('choose', { value: values.roles, error: errors.roles }) %>
<%- ui.buttons(ui.button({ label: 'Add person', primary: true }), ui.button({ label: 'Cancel', href: listOf(c.name), 'data-back': true })) %>
</form>
