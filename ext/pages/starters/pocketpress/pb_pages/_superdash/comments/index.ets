<% const ui = require('ui'), { date } = require('api'), { rows, state, blocked } = data, { can } = require(__hooks + '/pocketpress/can')
const button = (action, id, label, icon, more = {}) => ui.button({ label, icon, small: true, name: 'action', value: `${action}:${id}`, ...more })
const nothing = { waiting: ['Nothing is waiting.', "A reader's first comment waits here until you approve it."], shown: ['No comments on the site yet.', ''], hidden: ['No hidden comments.', ''] }[state]
-%>
<link rel="stylesheet" href="<%= asset('/comments/comments.css') %>">
<%- include('problem') %>
<% if (data.off) { %><%- ui.notice('info', 'Comments are off, so the site shows none. ', can(ctx.auth, 'pages') ? ui.link('Turn them on under Pages, Site', '/_/site/') : 'Someone who edits the site’s settings can turn them on.') %><% } -%>
<% if (data.mail) { %><%- ui.notice('warn', data.mail.title, '. ', data.mail.text) %><% } -%>
<% if (data.proxy) { %><%- ui.notice('warn', data.proxy.title, '. ', data.proxy.text, data.proxy.link ? ' ' : '', data.proxy.link ? ui.link('Name the header under Settings, Requests', '/_/application/requests') : '') %><% } -%>
<form method="post" action="/_/comments/?show=<%= blocked ? 'blocked' : state %>">
<% if (blocked) { -%>
<%- ui.table({
  columns: ['Reader', { label: 'Unblock', end: true, unseen: true }],
  rows: [
    ...blocked.map((r) => [r.name, button('unblock', r.id, 'Unblock', 'user-check')]),
    ...data.kept.map((k) => [ui.muted('Deleted their account, ', date(k.created).slice(0, 16), ' UTC. A new one with the same address starts blocked.'), button('forget', k.id, 'Unblock', 'user-check')]),
  ],
  empty: ui.empty({ title: 'Nobody is blocked.', text: 'A blocked reader can sign in, and can’t comment.', icon: 'user-x' }),
}) %>
<% } else { -%>
<%- ui.table({
  columns: ['Comment', { label: 'What to do', end: true, unseen: true }],
  rows: rows.map((c) => [
    [ui.html(`<p class="press-comment">${ui.escape(c.body)}</p>`), ui.muted(c.by?.name, c.by?.staff ? ' (staff)' : c.by?.blocked ? ' (blocked)' : '', ', ', date(c.created).slice(0, 16), ' UTC, on ', c.expand?.post ? ui.link(c.expand.post.title, `/blog/${c.expand.post.slug}#comment-${c.id}`, { target: '_blank' }) : 'a post')],
    ui.html(`<div class="press-comment-do">${[
      state !== 'shown' ? button('shown', c.id, state === 'waiting' ? 'Approve' : 'Show', 'check', { primary: state === 'waiting' }) : '',
      state !== 'hidden' ? button('hidden', c.id, 'Hide', 'eye-off') : '',
      ui.menu({ title: `More for the comment by ${c.by?.name}` },
        c.reader && !c.by?.blocked ? ui.button({ label: 'Block reader', icon: 'user-x', danger: true, href: `/_/comments/${c.id}/block`, 'data-panel': 'small' }) : '',
        ui.button({ label: 'Delete', icon: 'trash-2', danger: true, href: `/_/comments/${c.id}/delete`, 'data-panel': 'small' })),
    ].join('')}</div>`),
  ]),
  empty: ui.empty({ title: nothing[0], text: nothing[1], icon: 'message-circle' }),
}) %>
<% } -%>
</form>
<%- include('pager', { page: data.page, last: data.last }) %>
