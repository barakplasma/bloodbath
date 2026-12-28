<%# Says when the accounts of c can't sign in to Superdash, and where to let them. %>
<% const ui = require('ui'), { signsIn } = require('./roles') -%>
<% if (!signsIn(ctx, c.name)) { -%>
<%- ui.notice('warn', 'People in ', ui.mono(c.name), " can't sign in to this dashboard, whatever their role. To let them, turn on Superdash on the collection's ", ui.link('Sign-in tab', `/_/collections/${encodeURIComponent(c.name)}/sign-in`), '. Their roles work in the app itself either way.') %>
<% } -%>
