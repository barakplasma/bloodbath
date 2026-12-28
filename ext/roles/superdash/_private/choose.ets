<%# The roles to tick for a person: value, error. %>
<% const ui = require('ui'), { choice } = require('./roles') -%>
<% if (data.roles.length) { -%>
<%- ui.radios({ label: 'Roles', name: 'roles', many: true, value, error: locals.error, options: data.roles.map((r) => choice(r)) }) %>
<% } else { -%>
<%- ui.notice('info', 'There are no roles to give yet. ', ui.link('Add a role', '/_/roles/new'), ' first, or give this person one later.') %>
<% } -%>
