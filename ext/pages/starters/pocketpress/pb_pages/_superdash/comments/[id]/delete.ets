<% const ui = require('ui') -%>
<link rel="stylesheet" href="<%= asset('/comments/comments.css') %>">
<%- include('problem') %>
<blockquote class="press-comment"><%= data.comment.body %></blockquote>
<p>Delete it? This can't be undone. To only take it off the site, hide it.</p>
<%- ui.confirm({ label: 'Delete comment', icon: 'trash-2', danger: true, cancel: `/_/comments/?show=${data.comment.state}` }) %>
