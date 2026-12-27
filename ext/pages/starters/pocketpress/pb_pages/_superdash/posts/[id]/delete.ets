<% const { p } = data, { isPublic } = require('../_private/press') -%>
<%- include('problem') %>
<p>Delete <strong><%= p.title %></strong>? <% if (isPublic(p)) { %>It's on the site now, and links to it will stop working. <% } %>This can't be undone.</p>
<%- require('ui').confirm({ label: 'Delete post', icon: 'trash-2', danger: true, cancel: '/_/posts/' + p.id }) %>
