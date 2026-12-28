<% const ui = require('ui') -%>
<% slot('actions', () => { -%>
<%- ui.menu({ title: 'More' }, ui.button({ label: 'Delete role', icon: 'trash-2', danger: true, href: `/_/roles/${data.role.id}/delete` })) %>
<% }) -%>
<p>Code calls this role <%- ui.mono(data.role.name) %>. Changes apply at once to everyone who has it.</p>
<%- include('role', { button: 'Save' }) %>
