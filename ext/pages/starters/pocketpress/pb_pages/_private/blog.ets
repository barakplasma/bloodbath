<%
// The list of posts. As the site's home page it opens with the site's name and tagline.
const { postCards } = require(__hooks + '/pocketpress/render')
const { site, list, atHome } = locals as any
const path = atHome ? '/' : '/blog'
const address = (page: number) => (page > 1 ? `${path}?page=${page}` : path)
-%>
<header class="masthead<%= atHome ? ' masthead-home' : '' %>">
  <h1><%= atHome ? site.name : site.blog_label %></h1>
  <% if (atHome && site.tagline) { %><p class="standfirst"><%= site.tagline %></p><% } %>
</header>
<div class="listing">
  <% if (list.posts.length) { %>
  <%- postCards(ctx.app, list.posts, 2, true) %>
  <% } else { %>
  <p class="empty">Nothing is published yet.</p>
  <% } %>
  <% if (list.page > 1 || list.more) { %>
  <nav class="pager" aria-label="Pages of posts">
    <span><% if (list.page > 1) { %><a href="<%= address(list.page - 1) %>" rel="prev">Newer posts</a><% } %></span>
    <span>Page <%= list.page %></span>
    <span><% if (list.more) { %><a href="<%= address(list.page + 1) %>" rel="next">Older posts</a><% } %></span>
  </nav>
  <% } %>
</div>
