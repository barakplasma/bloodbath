<% const ui = require('ui'), { home } = require('../_private/media'), { picture, used } = data -%>
<link rel="stylesheet" href="<%= asset('/media/media.css') %>">
<%- include('problem') %>
<p class="press-one press-small"><img src="<%= picture.thumb %>" alt="<%= picture.alt %>"></p>
<% if (used.length) { -%>
<p>This picture is in use. Where it's in use now, there will be no picture:</p>
<ul>
<% for (const u of used) { %><li><%= u.kind %>: <%- u.href ? ui.link(u.title, u.href, { target: '_blank' }) : ui.escape(u.title) %></li>
<% } -%>
</ul>
<% } else { -%>
<p><%= data.looked %></p>
<% } -%>
<p>Delete it? This can't be undone.</p>
<%- ui.confirm({ label: 'Delete picture', icon: 'trash-2', danger: true, cancel: `${home}/${picture.id}` }) %>
