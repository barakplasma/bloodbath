<%- include('problem') %>
<p>Remove <code><%= data.line %></code>? These accounts lose what it lets them use, unless another grant or a role gives it.</p>
<%- require('ui').confirm({ label: 'Remove grant', icon: 'trash-2', danger: true, cancel: '/_/scopes/', fields: { was: data.was } }) %>
