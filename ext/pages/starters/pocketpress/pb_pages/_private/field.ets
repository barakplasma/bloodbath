<%
// One input of a form on the account pages.
const { name, label, type = 'text', value = '', error, help, ...rest } = locals as any
const about = [error && `${name}-error`, help && `${name}-help`].filter(Boolean).join(' ')
-%>
<div class="field">
  <label for="<%= name %>"><%= label %></label>
  <input id="<%= name %>" name="<%= name %>" type="<%= type %>" value="<%= value %>" required<% for (const [k, v] of Object.entries(rest)) { %> <%= k %>="<%= v %>"<% } %><% if (about) { %> aria-describedby="<%= about %>"<% } %><% if (error) { %> aria-invalid="true"<% } %>>
  <% if (error) { %><p class="wrong" id="<%= name %>-error"><%= error %></p><% } %>
  <% if (help) { %><p class="help" id="<%= name %>-help"><%= help %></p><% } %>
</div>
