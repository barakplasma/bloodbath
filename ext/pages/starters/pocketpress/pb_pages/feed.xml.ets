<%
const { settings, latest, authorNames, dateOf, homePage } = require(__hooks + '/pocketpress/site')
const { escapeText } = require(__hooks + '/pocketpress/render')
const site = settings(ctx.app)
const posts = latest(ctx.app, 20)
const names = authorNames(ctx.app, posts)
const { origin } = ctx.req.url
const blog = origin + (homePage(ctx.app) ? '/blog' : '/')
-%>
<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <channel>
    <title><%- escapeText(site.name) %></title>
    <link><%- escapeText(blog) %></link>
    <description><%- escapeText(site.tagline || site.name) %></description>
    <language>en</language>
    <atom:link href="<%- escapeText(origin) %>/feed.xml" rel="self" type="application/rss+xml"/>
    <% for (const post of posts) { const link = `${origin}/blog/${encodeURIComponent(post.getString('slug'))}` -%>
    <item>
      <title><%- escapeText(post.getString('title')) %></title>
      <link><%- escapeText(link) %></link>
      <guid isPermaLink="false"><%- post.id %></guid>
      <pubDate><%- dateOf(post.getString('published_at')).toUTCString() %></pubDate>
      <% if (names[post.getString('author')]) { %><dc:creator><%- escapeText(names[post.getString('author')]) %></dc:creator><% } %>
      <description><%- escapeText(post.getString('excerpt')) %></description>
    </item>
    <% } -%>
  </channel>
</rss>
