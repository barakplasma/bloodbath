<% const ui = require('ui'), { home } = require('../_private/media'), { picture } = data -%>
<link rel="stylesheet" href="<%= asset('/media/media.css') %>">
<% if (picture.mine) { slot('actions', () => { %><%- ui.button({ label: 'Delete', icon: 'trash-2', href: `${home}/${picture.id}/delete` }) %><% }) } -%>
<%- include('problem') %>
<p class="press-one"><img src="<%= picture.src %>" alt="<%= picture.alt %>"></p>
<%- ui.field({ label: 'Address' }, ui.copy(picture.src, 'Copy address')) %>
<% if (picture.mine) { -%>
<form method="post" data-unsaved>
<%- ui.input({ name: 'alt', label: 'Alt text', value: data.alt, error: data.errors.alt, maxlength: 300, help: 'What the picture shows, for people who can\'t see it. New places in a post or a page start with this text; ones it\'s in already keep theirs.' }) %>
<%- ui.buttons(ui.button({ label: 'Save', primary: true }), ui.button({ label: 'Cancel', href: home })) %>
</form>
<% } else { -%>
<%- ui.list([['Alt text', picture.alt || 'None']]) %>
<p><small>Someone else uploaded this picture. You can use it, but not change it.</small></p>
<% } -%>
