<% const ui = require('ui'), { values, errors } = data
const o = (name, label, help) => ({ name, label, help, error: errors[name], value: values[name] })
const theme = (value, name, about) => ({ value, label: ui.html(`<span class="press-theme"><span class="press-look ${value}" aria-hidden="true"></span><span>${name}<small>${about}</small></span></span>`) })
-%>
<link rel="stylesheet" href="<%= asset('/posts/press.css') %>">
<% slot('actions', () => { %><%- ui.button({ label: 'See the site', icon: 'external-link', href: '/', target: '_blank' }) %><% }) -%>
<%- include('problem') %>
<form method="post" data-unsaved>
<input type="hidden" name="was" value="<%= data.was %>">
<%- ui.input({ ...o('name', 'Name'), required: true, maxlength: 80 }) %>
<%- ui.input({ ...o('tagline', 'Tagline', 'A line under the name.'), maxlength: 200 }) %>
<%- ui.select({ ...o('home', 'Home page', 'What visitors see first. Only published pages are here.'), options: data.homes }) %>
<%- ui.radios({ ...o('theme', 'Theme'), options: [theme('paper', 'Paper', 'Warm, with serif letters'), theme('ink', 'Ink', 'Black and white, with straight edges'), theme('bright', 'Bright', 'Colorful and rounded')] }) %>
<%- ui.input({ ...o('footer', 'Footer', 'At the foot of every page.'), maxlength: 300 }) %>
<input type="hidden" name="has.comments" value="1">
<%- ui.toggle({ label: 'Comments', name: 'comments', checked: values.comments, help: 'Readers make an account and comment on posts. Turned off, no post shows its comments.' }) %>
<%- ui.buttons(ui.button({ label: 'Save', primary: true })) %>
</form>
