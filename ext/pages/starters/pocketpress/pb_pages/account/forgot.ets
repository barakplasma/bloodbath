<header class="page-header"><h1><%= data.sent ? 'Look at your email' : 'New password' %></h1></header>
<div class="account">
<%- include('said') %>
<% if (data.sent) { %>
  <p role="status">If <strong><%= data.typed %></strong> has an account, an email with a link is on its way.</p>
<% } else if (!data.ready) { %>
  <p>This site can't send email at the moment, so it can't send you a link for a new password.</p>
<% } else { %>
  <form method="post" class="form">
    <%- include('field', { name: 'email', label: 'Email', type: 'email', value: data.typed, help: 'We send a link to set a new password.', maxlength: 200, autocomplete: 'username' }) %>
    <p class="buttons"><button class="button button-primary">Send the link</button> <a href="/account/sign-in">Sign in</a></p>
  </form>
<% } %>
</div>
