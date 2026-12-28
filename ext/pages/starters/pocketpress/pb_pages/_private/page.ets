<%
// One page, for its own address, the home page and its preview.
const { bodyOf } = require(__hooks + '/pocketpress/site')
const { renderBody } = require(__hooks + '/pocketpress/render')
const { demoMode } = require(__hooks + '/pocketpress/demo')

const page = (locals as any).page as core.Record
-%>
<article class="page">
  <% if (page.getBool('show_title')) { %>
  <header class="page-header"><h1><%= page.getString('title') %></h1></header>
  <% } else { %>
  <h1 class="unseen"><%= page.getString('title') %></h1>
  <% } %>
  <div class="body">
<%- renderBody(bodyOf(page), { app: ctx.app, demo: demoMode() }) %>
  </div>
</article>
