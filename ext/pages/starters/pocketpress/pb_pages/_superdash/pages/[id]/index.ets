<% const ui = require('ui'), { stateBadge } = require('../../posts/_private/press'), { addressOf } = require('../_private/page'), { p, home } = data -%>
<% if (p) slot('actions', () => { -%>
<% if (p.id === home) { %><%- ui.badge('Home page', 'info') %><% } -%>
<%- p.status === 'published' ? ui.button({ label: 'See it on the site', icon: 'external-link', href: addressOf(p, home), target: '_blank' }) : stateBadge(p) %>
<%- ui.button({ label: 'Delete', icon: 'trash-2', href: `/_/pages/${p.id}/delete`, 'data-panel': 'small' }) %>
<% }) -%>
<%- include('page-form') %>
