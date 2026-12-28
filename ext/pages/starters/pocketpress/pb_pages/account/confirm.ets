<header class="page-header"><h1>Finish your account</h1></header>
<div class="account">
<% if (!data.reader) { %>
  <p class="notice notice-bad" role="alert">This link was used already, or it's too old.</p>
  <p><a href="/account/sign-in">Sign in</a>, or <a href="/account/sign-up">ask for a new link</a>.</p>
<% } else { %>
  <form method="post" class="form">
    <p>Your account is for <strong><%= data.email %></strong>.</p>
    <input type="hidden" name="username" autocomplete="username" value="<%= data.email %>">
    <%- include('field', { name: 'name', label: 'Name', value: data.name, error: data.errors.name, help: 'Everyone sees it beside your comments. It needn’t be your real one.', maxlength: 40, autocomplete: 'nickname' }) %>
    <%- include('field', { name: 'password', label: 'Password', type: 'password', error: data.errors.password, help: 'At least 8 characters.', minlength: 8, autocomplete: 'new-password' }) %>
    <p class="buttons"><button class="button button-primary">Make the account</button></p>
  </form>
<% } %>
</div>
