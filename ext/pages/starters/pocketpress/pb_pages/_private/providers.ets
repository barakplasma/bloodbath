<% const { providers, verb } = locals as any -%>
<% if (providers.length) { %>
<p class="buttons"><% for (const p of providers) { %><a class="button button-secondary" href="/account/provider?name=<%= p.name %>"><%= verb %> with <%= p.label %></a> <% } %></p>
<% } %>
