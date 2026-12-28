<% const ui = require('ui') -%>
<% if (data.demo) { -%>
<p>The demo doesn't block readers: everyone who tries it shares one login. On your own site, a blocked reader can't comment, and their comments are hidden.</p>
<%- ui.buttons(ui.button({ label: 'Back', href: '/_/comments/' })) %>
<% } else { -%>
<p><%= data.name %> can't comment any more, and all their comments are hidden. You can unblock them under Blocked readers.</p>
<%- ui.confirm({ label: 'Block reader', icon: 'user-x', danger: true, cancel: `/_/comments/?show=${data.comment.state}` }) %>
<% } -%>
