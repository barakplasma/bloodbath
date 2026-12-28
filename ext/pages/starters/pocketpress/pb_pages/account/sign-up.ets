<header class="page-header"><h1><%= data.sent ? 'Look at your email' : 'Make an account' %></h1></header>
<div class="account">
<%- include('said') %>
<% if (data.sent) { %>
  <p role="status">We sent an email to <strong><%= data.typed %></strong>. Open the link in it to choose your name and password.</p>
  <p>Nothing there in a few minutes? Look in your spam folder, and check the address above. <a href="/account/sign-up">Try again</a></p>
<% } else if (!data.any) { %>
  <p>New accounts aren't open at the moment. If you have one, <a href="/account/sign-in">sign in</a>.</p>
<% } else { %>
  <p>With an account you can comment on posts.</p>
  <%- include('providers', { providers: data.providers, verb: 'Continue' }) %>
  <% if (data.email) { %>
  <form method="post" class="form">
    <%- include('field', { name: 'email', label: 'Email', type: 'email', value: data.typed, help: "We send a link to it. It isn't shown on the site.", maxlength: 200, autocomplete: 'email' }) %>
    <p class="buttons"><button class="button button-primary">Send the link</button></p>
  </form>
  <% } %>
  <p>Have an account? <a href="/account/sign-in">Sign in</a>.</p>
<% } %>
</div>
