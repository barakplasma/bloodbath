<% const { inWords, nameOf } = require('../_private/roles'), { role, held } = data, n = held.reduce((sum, c) => sum + c.n, 0) -%>
<%- include('problem') %>
<p>Delete the role <strong><%= nameOf(role) %></strong>? This can't be undone.</p>
<% if (n) { -%>
<p><strong><%= inWords(held) %></strong> <%= n === 1 ? 'loses' : 'lose' %> this role, and what it lets them do unless another role of theirs allows it too. <%= n === 1 ? 'Their account stays' : 'Their accounts stay' %>.</p>
<% } else { -%>
<p>Nobody has it.</p>
<% } -%>
<%- require('ui').confirm({ label: 'Delete role', icon: 'trash-2', danger: true, cancel: '/_/roles/' + role.id }) %>
