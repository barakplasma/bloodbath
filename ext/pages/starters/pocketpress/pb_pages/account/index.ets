<% const { me, errors } = data -%>
<header class="page-header"><h1>Your account</h1></header>
<div class="account">
<%- include('said') %>
<% if (me.staff) { %>
  <p>You're signed in as <strong><%= me.name %></strong> (<%= data.email %>), from the staff. Your comments show your name and “Staff”. Change your name and password in <a href="/_/">the dashboard</a>, which has a sign-in of its own.</p>
<% } else { %>
  <p>You're signed in as <strong><%= data.email %></strong>. The site doesn't show this address.</p>
  <% if (!data.confirmed) { %><p class="notice">Confirm your address before you comment: <a href="/account/sign-up">send the email again</a>.</p><% } %>
<% } %>
  <form method="post" action="/account/sign-out" class="form"><p class="buttons"><button class="button button-secondary">Sign out</button></p></form>
<% if (data.demo) { %>
  <p class="notice">In the demo, names and passwords stay as they are.</p>
<% } else if (!me.staff) { %>
  <h2>Your name</h2>
  <form method="post" action="/account" class="form">
    <%- include('field', { name: 'name', label: 'Name', value: data.typed ?? me.name, error: errors.name, help: 'Everyone sees it beside your comments.', maxlength: 40, autocomplete: 'nickname' }) %>
    <p class="buttons"><button class="button button-primary" name="action" value="name">Save name</button></p>
  </form>
  <h2>Your password</h2>
  <% if (!data.password) { %>
  <p>You have none, and sign in without one. To set one, <a href="/account/forgot">ask for a link</a>.</p>
  <% } else { %>
  <p>A new one signs out every other browser, and ends your API tokens and connected apps.</p>
  <form method="post" action="/account" class="form">
    <input type="hidden" name="username" autocomplete="username" value="<%= data.email %>">
    <%- include('field', { name: 'old', label: 'Password now', type: 'password', error: errors.old, autocomplete: 'current-password' }) %>
    <%- include('field', { name: 'password', label: 'New password', type: 'password', error: errors.password, help: 'At least 8 characters.', minlength: 8, autocomplete: 'new-password' }) %>
    <p class="buttons"><button class="button button-primary" name="action" value="password">Change password</button></p>
  </form>
  <% } %>
  <% if (data.links.length) { %>
  <h2>Other ways to sign in</h2>
  <form method="post" action="/account" class="form">
    <% for (const l of data.links) { %>
    <p><%= l.label %> <% if (l.removable) { %><button class="button button-secondary" name="action" value="unlink:<%= l.id %>" aria-label="Remove <%= l.label %>">Remove</button><% } else { %>(the only way into your account)<% } %></p>
    <% } %>
  </form>
  <% } %>
  <h2>Delete your account</h2>
  <p>This deletes your comments too. <a href="/account/delete">Delete it</a></p>
<% } %>
</div>
