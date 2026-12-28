<%# The form of a page. data.p is the page, or nothing for a new one. %>
<% const ui = require('ui'), { bodyField, previewed } = require('../../posts/_private/press'), { menuFields } = require('./page'), { p, values, errors } = data, live = p?.status === 'published', home = p && data.home === p.id
const o = (name, label, help) => ({ name, label, help, error: errors[name], value: values[name] })
-%>
<link rel="stylesheet" href="<%= asset('/posts/press.css') %>">
<link rel="stylesheet" href="<%= asset('/media/editor.css') %>">
<script src="<%= asset('/media/editor.js') %>" defer></script>
<script src="<%= asset('/posts/press.js') %>" defer></script>
<%- include('problem') %>
<%- previewed(ctx, `/_/pages/${p?.id}/preview`) %>
<form method="post" action="<%= p ? '/_/pages/' + p.id : '/_/pages/new' %>" data-unsaved data-press class="press">
<% if (p) { %><input type="hidden" name="was" value="<%= data.was %>"><% } %>
<% if (data.asksHome) { -%>
<div role="note" class="warn"><p>This is the home page, so nothing is saved yet. As a draft it's off the site, and visitors to the home page get the blog instead.</p>
<%- ui.button({ label: 'Back to draft, and show the blog', name: 'action', value: 'draft-home' }) %></div>
<% } -%>
<div class="press-cols">
<div>
<%- ui.input({ ...o('title', 'Title'), required: true, maxlength: 200, autofocus: !p && !data.problem }) %>
<%- bodyField('page', values.body, errors.body) %>
</div>
<div>
<%- ui.input({ ...o('slug', 'Address', live ? 'After the site\'s own address. Links to the old one stop working when you change it.' : 'After the site\'s own address. Left empty, it\'s made from the title.'), maxlength: 120, autocapitalize: 'off', spellcheck: 'false' }) %>
<%- ui.textarea({ ...o('description', 'Description', 'For search engines and shared links.'), rows: 3, maxlength: 400 }) %>
<%- include('inputs', { fields: menuFields, values, errors }) %>
</div>
</div>
<%# Enter in a field presses the first button, so the first one never publishes. -%>
<%- ui.buttons(...(live ? [
  ui.button({ label: 'Update', primary: true, name: 'action', value: 'save' }),
  ui.button({ label: 'Back to draft', name: 'action', value: 'draft' }),
] : [
  ui.button({ label: 'Save', name: 'action', value: 'save' }),
  ui.button({ label: 'Publish', primary: true, name: 'action', value: 'publish' }),
]), ui.button({ label: live ? 'Update and preview' : 'Save and preview', icon: 'eye', name: 'action', value: 'preview', 'data-preview': true })) %>
</form>
