<%# The form of a post. data.p is the post, or nothing for a new one. %>
<% const ui = require('ui'), { bodyField, previewed } = require('./press'), { me, p, values, errors } = data, live = p?.status === 'published'
const o = (name, label, help) => ({ name, label, help, error: errors[name], value: values[name] })
-%>
<link rel="stylesheet" href="<%= asset('/posts/press.css') %>">
<link rel="stylesheet" href="<%= asset('/media/editor.css') %>">
<script src="<%= asset('/media/editor.js') %>" defer></script>
<script src="<%= asset('/posts/press.js') %>" defer></script>
<%- include('problem') %>
<%- previewed(ctx, `/_/posts/${p?.id}/preview`) %>
<form method="post" action="<%= p ? '/_/posts/' + p.id : '/_/posts/new' %>" data-unsaved data-press class="press">
<% if (p) { %><input type="hidden" name="was" value="<%= data.was %>"><% } %>
<div class="press-cols">
<div>
<%- ui.input({ ...o('title', 'Title'), required: true, maxlength: 200, autofocus: !p && !data.problem }) %>
<%- bodyField('post', values.body, errors.body) %>
</div>
<div>
<% if (me.publishes) { -%>
<%- ui.input({ ...o('published_at', 'Publish date (UTC)', live ? 'A date in the future takes it off the site until then.' : 'Left empty, it\'s when you publish. A date in the future schedules it.'), type: 'datetime-local' }) %>
<% } -%>
<% if (me.all) { -%>
<%- ui.select({ ...o('author', 'Author'), options: data.people }) %>
<% } else { -%>
<input type="hidden" name="author" value="<%= values.author %>">
<% } -%>
<%- ui.input({ ...o('cover', 'Cover picture'), maxlength: 300, 'data-press-image': true }) %>
<%- ui.input({ ...o('cover_alt', 'What the cover shows', 'For readers who can\'t see it.'), maxlength: 300 }) %>
<%- ui.textarea({ ...o('excerpt', 'Excerpt', 'Shown in lists of posts. Left empty, it\'s the start of the text.'), rows: 3, maxlength: 400, placeholder: data.auto }) %>
<%- ui.input({ ...o('slug', 'Address', live ? 'After /blog/. Links to the old address stop working when you change it.' : 'After /blog/. Left empty, it\'s made from the title.'), maxlength: 120, autocapitalize: 'off', spellcheck: 'false' }) %>
<input type="hidden" name="has.comments_closed" value="1">
<%- ui.checkbox({ label: 'Close comments', name: 'comments_closed', checked: values.comments_closed, help: 'The ones it has stay on the page.' }) %>
</div>
</div>
<%# Enter in a field presses the first button, so the first one never publishes. -%>
<%- ui.buttons(...(live ? [
  ui.button({ label: 'Update', primary: true, name: 'action', value: 'save' }),
  ui.button({ label: 'Back to draft', name: 'action', value: 'draft' }),
] : me.publishes ? [
  ui.button({ label: 'Save', name: 'action', value: 'save' }),
  ui.button({ label: 'Publish', primary: true, name: 'action', value: 'publish' }),
  p?.status === 'review' ? ui.button({ label: 'Back to draft', name: 'action', value: 'draft' }) : '',
] : p?.status === 'review' ? [
  ui.button({ label: 'Save', primary: true, name: 'action', value: 'save' }),
  ui.button({ label: 'Back to draft', name: 'action', value: 'draft' }),
] : [
  ui.button({ label: 'Save draft', name: 'action', value: 'draft' }),
  ui.button({ label: 'Send for review', primary: true, name: 'action', value: 'review' }),
]), ui.button({ label: live ? 'Update and preview' : 'Save and preview', icon: 'eye', name: 'action', value: 'preview', 'data-preview': true })) %>
</form>
