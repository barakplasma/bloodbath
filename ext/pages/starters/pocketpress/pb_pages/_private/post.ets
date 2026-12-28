<%
// One post, for its own page and its preview.
const { bodyOf, authorNames, latest, longDate } = require(__hooks + '/pocketpress/site')
const { renderBody, postCards } = require(__hooks + '/pocketpress/render')
const { demoMode } = require(__hooks + '/pocketpress/demo')
const { imageAddress, plainText, problem } = require(__hooks + '/pocketpress/document')

const post = (locals as any).post as core.Record
const body = bodyOf(post)
const text: string = problem(body) ? '' : plainText(body)
const minutes = Math.max(1, Math.round(text.split(' ').length / 220))
const excerpt = post.getString('excerpt')
const date = post.getString('published_at')
const author = authorNames(ctx.app, [post])[post.getString('author')]
const cover = imageAddress(post.getString('cover'))
const more = latest(ctx.app, 3, post.id)
// An excerpt taken from the text would say the same thing twice.
const standfirst = excerpt && !text.startsWith(excerpt.replace(/…$/, '').trim()) ? excerpt : ''
-%>
<article class="post">
  <header class="post-header">
    <h1><%= post.getString('title') %></h1>
    <% if (standfirst) { %><p class="standfirst"><%= standfirst %></p><% } %>
    <p class="meta">
      <% if (author) { %><span><%= author %></span><% } %>
      <% if (date) { %><time datetime="<%= date.slice(0, 10) %>"><%= longDate(date) %></time><% } %>
      <% if (text) { %><span><%= minutes %> min read</span><% } %>
    </p>
  </header>
  <% if (cover) { %><img class="post-cover" src="<%= cover %>" alt="<%= post.getString('cover_alt') %>"><% } %>
  <div class="body">
<%- renderBody(body, { app: ctx.app, demo: demoMode() }) %>
  </div>
</article>
<% if ((locals as any).comments) { %><%- include('comments', { comments: (locals as any).comments, post }) %><% } %>
<% if (more.length) { %>
<section class="more" aria-labelledby="more">
  <h2 id="more">More posts</h2>
  <%- postCards(ctx.app, more, 3) %>
</section>
<% } %>
