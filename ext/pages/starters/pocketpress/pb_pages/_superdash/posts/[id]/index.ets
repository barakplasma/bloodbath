<% const ui = require('ui'), { minute, isPublic, paragraphs, scheduled, stateBadge } = require('../_private/press'), { p } = data -%>
<% if (p) slot('actions', () => { -%>
<%- isPublic(p) ? ui.button({ label: 'See it on the site', icon: 'external-link', href: '/blog/' + p.slug, target: '_blank' }) : data.reading ? ui.button({ label: 'Preview', icon: 'eye', href: `/_/posts/${p.id}/preview`, target: '_blank' }) : stateBadge(p) %>
<% if (!data.reading) { %><%- ui.button({ label: 'Delete', icon: 'trash-2', href: `/_/posts/${p.id}/delete`, 'data-panel': 'small' }) %><% } -%>
<% }) -%>
<% if (data.reading) { -%>
<link rel="stylesheet" href="<%= asset('/posts/press.css') %>">
<%- ui.notice('info', !data.own ? `This is ${data.by || 'someone else'}'s post, so you can't change it.`
  : scheduled(p) ? `This post is scheduled for ${minute(p.published_at)}. You can't change posts once they're scheduled or published.`
  : "This post is published. You can't change posts once they're published.") %>
<%- ui.list([['Published', p.published_at ? minute(p.published_at) : ''], ['Address', '/blog/' + p.slug], ['Excerpt', p.excerpt]]) %>
<article class="press-text">
<% if (require(__hooks + '/pocketpress/document').imageAddress(p.cover)) { %><img src="<%= p.cover %>" alt="<%= p.cover_alt %>"><% } -%>
<% for (const text of paragraphs(p.body)) { %><p><%= text %></p>
<% } -%>
</article>
<% } else { -%>
<%- include('post-form') %>
<% } -%>
