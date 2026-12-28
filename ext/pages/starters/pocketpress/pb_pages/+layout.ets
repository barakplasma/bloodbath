<%
const { settings, nav } = require(__hooks + '/pocketpress/site')
const { demoMode } = require(__hooks + '/pocketpress/demo')
const { imageAddress } = require(__hooks + '/pocketpress/document')

const site = settings(ctx.app)
const links = nav(ctx.app)
const demo = demoMode()
const { origin, pathname } = ctx.req.url
const here = pathname.replace(/\/+$/, '') || '/'

const title: string = meta('title') || ''
const fullTitle = title && title !== site.name ? `${title} · ${site.name}` : site.name
const description: string = meta('description') || site.tagline
const canonical: string = meta('canonical') || here
const cover = imageAddress(meta('image'))
const indexed = !demo && !meta('noindex') && !ctx.error
-%>
<!doctype html>
<html lang="en" data-theme="<%= site.theme %>">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title><%= fullTitle %></title>
  <% if (description) { %><meta name="description" content="<%= description %>"><% } %>
  <% if (!indexed) { %><meta name="robots" content="noindex"><% } else { %><link rel="canonical" href="<%= origin + canonical %>"><% } %>
  <meta property="og:site_name" content="<%= site.name %>">
  <meta property="og:title" content="<%= title || site.name %>">
  <meta property="og:type" content="<%= meta('type') || 'website' %>">
  <% if (indexed) { %><meta property="og:url" content="<%= origin + canonical %>"><% } %>
  <% if (description) { %><meta property="og:description" content="<%= description %>"><% } %>
  <% if (cover) { %>
  <meta property="og:image" content="<%= origin + cover %>">
  <% if (meta('imageAlt')) { %><meta property="og:image:alt" content="<%= meta('imageAlt') %>"><% } %>
  <% } %>
  <meta name="twitter:card" content="<%= cover ? 'summary_large_image' : 'summary' %>">
  <% if (meta('published')) { %><meta property="article:published_time" content="<%= meta('published') %>"><% } %>
  <meta name="color-scheme" content="light dark">
  <link rel="icon" href="<%= asset('/assets/icon.svg') %>" type="image/svg+xml">
  <link rel="alternate" type="application/rss+xml" title="<%= site.name %>" href="/feed.xml">
  <link rel="stylesheet" href="<%= asset('/assets/site.css') %>">
  <% if (demo) { %><script src="<%= asset('/assets/demo.js') %>" defer></script><% } %>
</head>
<body>
  <a class="skip" href="#main">Skip to content</a>
  <% if (demo) { %><%- include('/demo-bar') %><% } %>
  <%- slot('bar') %>
  <header class="site-header">
    <a class="brand" href="/"><%= site.name %></a>
    <% if (links.length) { %>
    <button class="menu-open" type="button" popovertarget="menu">Menu</button>
    <nav id="menu" class="menu" aria-label="Main" popover>
      <button class="menu-close" type="button" popovertarget="menu" popovertargetaction="hide">Close</button>
      <ul role="list">
        <% for (const link of links) { %>
        <li><a href="<%= link.href %>"<% if (link.href === here) { %> aria-current="page"<% } %>><%= link.label %></a></li>
        <% } %>
      </ul>
    </nav>
    <% } %>
  </header>
  <main id="main" tabindex="-1">
<%- slot() %>
  </main>
  <footer class="site-footer">
    <div class="footer-about">
      <p class="footer-name"><%= site.name %></p>
      <% if (site.tagline) { %><p><%= site.tagline %></p><% } %>
    </div>
    <nav aria-label="Footer">
      <ul role="list">
        <% for (const link of links) { %><li><a href="<%= link.href %>"><%= link.label %></a></li><% } %>
        <li><a href="/feed.xml">RSS feed</a></li>
      </ul>
    </nav>
    <% if (site.footer) { %><p class="footer-note"><%= site.footer %></p><% } %>
  </footer>
</body>
</html>
