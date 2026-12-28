<% const { p, home } = data -%>
<%- include('problem') %>
<p>Delete <strong><%= p.title %></strong>? <% if (home) { %>It's the home page: visitors will get the blog there instead. <% } else if (p.status === 'published') { %>It's on the site now, and links to it will stop working. <% } %>This can't be undone.</p>
<%- require('ui').confirm({ label: 'Delete page', icon: 'trash-2', danger: true, cancel: '/_/pages/' + p.id, fields: { home: home ? '1' : '' } }) %>
