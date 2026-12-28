<%
const { logins, nextReset } = require(__hooks + '/pocketpress/demo')
const { readerLogin } = require(__hooks + '/pocketpress/comments-demo')
const reset: string = nextReset().toISOString()
-%>
<aside class="demo-bar" aria-label="About this demo">
  <p><strong>This is a public demo.</strong> <a href="/_/login">Sign in</a> to try the dashboard:</p>
  <ul role="list">
    <% for (const login of logins) { %><li><%= login.role %> <code><%= login.email %></code> <code><%= login.password %></code></li><% } %>
    <li>reader, for comments: <code><%= readerLogin.email %></code> <code><%= readerLogin.password %></code> (<a href="/account/sign-in">sign in here</a>)</li>
  </ul>
  <p>It resets at <time datetime="<%= reset %>" data-reset><%= reset.slice(11, 16) %> UTC</time>.</p>
</aside>
