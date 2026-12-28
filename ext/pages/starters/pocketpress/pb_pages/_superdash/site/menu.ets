<% const ui = require('ui'), { list, errors, at } = data, shown = list.filter((i) => i.shown)
const move = (way, i, off) => ui.button({ icon: way === 'up' ? 'arrow-up' : 'arrow-down', title: `Move ${i.label || i.title} ${way}`, small: true, name: 'action', value: `${way}:${i.id}`, disabled: off,
  autofocus: !off && at.split(':')[1] === i.id && (at === `${way}:${i.id}` || i === shown[way === 'up' ? shown.length - 1 : 0]) })
-%>
<link rel="stylesheet" href="<%= asset('/posts/press.css') %>">
<%- include('problem') %>
<p class="lead">The links at the top of every page of the site.</p>
<form method="post" action="/_/site/menu" data-unsaved>
<input type="hidden" name="was" value="<%= data.was %>">
<% for (const i of list) { %><input type="hidden" name="has.<%= i.id %>" value="1"><% } %>
<%# Enter in a name presses the first button: this one saves, and moves nothing. -%>
<button hidden name="action" value="save">Save</button>
<%- ui.table({
  class: 'press-menu',
  columns: ['Name in the menu', 'Page', 'In the menu', { label: 'Order', end: true }],
  rows: list.map((i) => [
    ui.input({ name: 'label.' + i.id, value: i.label, placeholder: i.title, maxlength: 40, error: errors[i.id], 'aria-label': `Name of ${i.title} in the menu` }),
    [i.title, ui.html('<br>'), ui.muted(i.address)],
    ui.toggle({ label: 'Show', name: 'shown.' + i.id, checked: i.shown, 'aria-label': `Show ${i.title} in the menu` }),
    shown.includes(i) ? ui.buttons(move('up', i, i === shown[0]), move('down', i, i === shown.at(-1))) : '',
  ]),
}) %>
<p class="help">Drafts aren't here. Publish a page under <a href="/_/pages/">Pages</a> to put it in the menu.</p>
<%- ui.buttons(ui.button({ label: 'Save', primary: true, name: 'action', value: 'save' })) %>
</form>
