<header class="page-header"><h1>Sign in</h1></header>
<div class="account">
<%- include('said') %>
<% if (data.login) { %><p class="notice">To comment in this demo, sign in as <code><%= data.login.email %></code> with the password <code><%= data.login.password %></code>.</p><% } %>
<%- include('providers', { providers: data.providers, verb: 'Sign in' }) %>
<% if (data.password) { %>
  <form method="post" class="form">
    <%- include('field', { name: 'email', label: 'Email', type: 'email', value: data.email, autocomplete: 'username' }) %>
    <%- include('field', { name: 'password', label: 'Password', type: 'password', autocomplete: 'current-password' }) %>
    <p class="buttons"><button class="button button-primary">Sign in</button><% if (!data.login) { %> <a href="/account/forgot">Forgot your password?</a><% } %></p>
  </form>
<% } %>
<% if (data.open) { %><p>New here? <a href="/account/sign-up">Make an account</a>.</p><% } else if (!data.login) { %><p>New accounts aren't open at the moment.</p><% } %>
</div>
