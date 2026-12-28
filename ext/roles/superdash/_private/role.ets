<% const ui = require('ui'), { choice } = require('./roles'), { values, errors, role, groups } = data -%>
<link rel="stylesheet" href="<%= asset('/roles/roles.css') %>">
<%- include('problem') %>
<form method="post" class="settings" data-unsaved>
<% if (role) { %><input type="hidden" name="was" value="<%= data.was %>"><% } -%>
<%- ui.input({ label: 'Name', name: 'label', value: values.label, error: errors.label, required: true, autocomplete: 'off', placeholder: 'Editor', autofocus: !role }) %>
<%- ui.input({ label: 'Description', name: 'description', value: values.description, error: errors.description, autocomplete: 'off', placeholder: 'Who it is for' }) %>
<h2>What people with this role may do</h2>
<% if (errors.scopes) { %><p class="wrong"><%= errors.scopes %></p><% } -%>
<% for (const g of groups) { -%>
<%- ui.radios({ label: g.label, name: 'scopes', many: true, value: values.scopes, options: g.scopes.map((p) => choice(p, [ui.mono(p.name), p.inUse ? '' : [' ', ui.badge('Not in use', 'warn')]], p.name)) }) %>
<% } -%>
<% if (groups.some((g) => g.scopes.some((p) => !p.inUse))) { -%>
<p class="help about">Nothing declares the ones that aren't in use: the code that did is gone, or their extension is off. The role keeps them, and they work again when it's back.</p>
<% } -%>
<% for (const p of data.undeclared) { -%>
<%- ui.notice('warn', ui.mono(p.folder + '/+superdash.ts'), ' asks for the scope ', ui.mono(p.name), ', which nothing declares. Check the name, or add it to ', ui.mono('$scopes.declare'), ' in a hook.') %>
<% } -%>
<% if (!groups.length) { -%>
<%- ui.notice('info', "There are no scopes to choose from yet. The app's code and its extensions declare them. In yours, use ", ui.mono('$scopes.declare'), ' in a hook, or ', ui.mono('scopes'), " in a page's ", ui.mono('+superdash.ts'), '.') %>
<% } -%>
<% if (!role) { -%>
<h2>For code</h2>
<%- ui.input({ label: 'Code name', name: 'name', value: values.name, error: errors.name, autocomplete: 'off', spellcheck: 'false', placeholder: 'Made from the name', help: "What the app's code calls this role. It can't be changed later. Leave it empty if you aren't sure." }) %>
<% } -%>
<%- ui.buttons(ui.button({ label: button, primary: true }), ui.button({ label: 'Cancel', href: '/_/roles', 'data-back': true })) %>
</form>
