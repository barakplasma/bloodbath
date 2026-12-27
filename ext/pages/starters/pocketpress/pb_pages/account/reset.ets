<header class="page-header"><h1>New password</h1></header>
<div class="account">
<% if (!data.reader) { %>
  <p class="notice notice-bad" role="alert">This link was used already, or it's too old.</p>
  <p><a href="/account/forgot">Ask for a new one</a>.</p>
<% } else { %>
  <form method="post" class="form">
    <p>For <strong><%= data.email %></strong>. Every browser that is signed in now will be signed out, and API tokens and connected apps end.<% if (data.links.length) { %> Signing in with <%= data.links.join(' and ') %> is removed too. You can use it again if it has the same email address.<% } %></p>
    <input type="hidden" name="username" autocomplete="username" value="<%= data.email %>">
    <%- include('field', { name: 'password', label: 'New password', type: 'password', error: data.errors.password, help: 'At least 8 characters.', minlength: 8, autocomplete: 'new-password' }) %>
    <p class="buttons"><button class="button button-primary">Set password</button></p>
  </form>
<% } %>
</div>
