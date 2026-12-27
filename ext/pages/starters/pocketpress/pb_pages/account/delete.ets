<header class="page-header"><h1>Delete your account</h1></header>
<div class="account">
  <p>This deletes the account for <strong><%= data.email %></strong><% if (data.count) { %> and <%= data.count === 1 ? 'your comment' : `your ${data.count} comments` %><% } %>. It can't be undone.</p>
  <form method="post" class="form">
    <% if (!data.password) { %>
    <% if (data.errors.password) { %><p class="wrong" role="alert"><%= data.errors.password %></p><% } %>
    <p><label><input type="checkbox" name="sure" value="yes" required> I'm sure</label></p>
    <% } else { %>
    <%- include('field', { name: 'password', label: 'Your password', type: 'password', error: data.errors.password, autocomplete: 'current-password' }) %>
    <% } %>
    <p class="buttons"><button class="button button-primary">Delete account</button> <a href="/account">Keep it</a></p>
  </form>
</div>
