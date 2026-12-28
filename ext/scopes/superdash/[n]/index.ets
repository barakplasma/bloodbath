<% slot('actions', () => { %><%- require('ui').menu({ label: 'More', icon: 'ellipsis' }, require('ui').button({ label: 'Remove', icon: 'trash-2', danger: true, href: `/_/scopes/${ctx.params.n}/remove` })) %><% }) -%>
<%- include('grant', { button: 'Save' }) %>
