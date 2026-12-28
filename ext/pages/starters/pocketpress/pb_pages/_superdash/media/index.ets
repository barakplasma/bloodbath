<% const ui = require('ui'), { count } = require('api'), { home } = require('./_private/media') -%>
<link rel="stylesheet" href="<%= asset('/media/media.css') %>">
<script src="<%= asset('/media/media.js') %>" defer></script>
<% if (data.problems) { -%>
<% for (const p of data.problems) { %><%- ui.notice('bad', p) %><% } %>
<% if (data.done) { %><%- ui.notice('ok', count(data.done, 'picture') + ' uploaded.') %><% } -%>
<% } -%>
<%- ui.form({ method: 'post', enctype: 'multipart/form-data', 'data-press-upload': true, class: 'press-upload' },
  ui.file({ name: 'file', label: 'Add pictures', multiple: true, required: true, accept: 'image/jpeg,image/png,image/webp,image/gif', help: 'JPEG, PNG, WebP or GIF, up to 4 MB each.' }),
  ui.button({ label: 'Upload', icon: 'upload' })) %>
<% if (data.items.length) { -%>
<p><small><%= count(data.total, 'picture') %></small></p>
<ul class="press-media">
<% for (const m of data.items) { -%>
<li><a href="<%= home %>/<%= m.id %>" data-panel aria-label="<%= m.alt || 'Picture without alt text' %>"><img src="<%= m.thumb %>" alt="" loading="lazy"></a><small><%= m.alt || 'No alt text' %></small></li>
<% } -%>
</ul>
<% } else { -%>
<%- ui.empty({ title: 'No pictures yet.', icon: 'image' }) %>
<% } -%>
<%- include('pager', { page: data.page, last: data.last }) %>
