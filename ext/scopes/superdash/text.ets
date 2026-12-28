<% const ui = require('ui') -%>
<%- include('problem') %>
<form method="post" class="settings" data-unsaved>
<input type="hidden" name="was" value="<%= data.was %>">
<%- ui.textarea({ label: 'Grants', name: 'rows', code: true, value: data.text, placeholder: data.field.placeholder, help: data.field.help }) %>
<%- ui.buttons(ui.button({ label: 'Save', primary: true })) %>
</form>
