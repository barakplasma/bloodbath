<%
// The comments under a post, and the form for a new one. blog/[slug].ts reads and saves them.
const { longDate } = require(__hooks + '/pocketpress/site')
const { longest } = require(__hooks + '/pocketpress/comments')
const { comments: c, post } = locals as any
const here = `/blog/${post.getString('slug')}`
const states: any = { waiting: 'Waiting for approval. Only you see it.', hidden: 'Taken off the site. Only you see it.' }
-%>
<section class="comments" id="comments" aria-labelledby="comments-title">
  <h2 id="comments-title"><%= c.total === 1 ? '1 comment' : c.total ? `${c.total} comments` : 'Comments' %></h2>
  <% if (c.said) { %><p class="notice" role="status"><%= c.said %></p><% } %>
  <% if (c.list.length) { %>
  <ol role="list" class="comment-list">
    <% for (const one of c.list) { %>
    <li class="comment" id="comment-<%= one.id %>">
      <p class="meta"><strong><%= one.name %></strong><% if (one.staff) { %><span>Staff</span><% } %><time datetime="<%= one.created.slice(0, 10) %>"><%= longDate(one.created) %></time></p>
      <p class="comment-text"><%= one.body %></p>
      <% if (one.mine) { %>
      <% if (states[one.state]) { %><p class="comment-state"><%= states[one.state] %></p><% } %>
      <details class="comment-delete">
        <summary>Delete</summary>
        <form method="post" action="<%= here %>">
          <button class="button button-secondary" name="delete" value="<%= one.id %>">Delete this comment for good</button>
        </form>
      </details>
      <% } %>
    </li>
    <% } %>
  </ol>
  <% } else if (c.open) { %><p>No comments yet.</p><% } %>
  <% if (c.last > 1) { %>
  <nav class="pager" aria-label="Pages of comments">
    <span><% if (c.page > 1) { %><a href="<%= here %>?comments=<%= c.page - 1 %>#comments">Older</a><% } %></span>
    <span>Page <%= c.page %> of <%= c.last %></span>
    <span><% if (c.page < c.last) { %><a href="<%= here %>?comments=<%= c.page + 1 %>#comments">Newer</a><% } %></span>
  </nav>
  <% } %>
  <% if (c.problem) { %><p class="notice notice-bad" role="alert" id="problem"><%= c.problem %></p><% } %>
  <% if (!c.open) { %>
  <p class="comment-note">Comments on this post are closed.</p>
  <% } else if (c.me && !c.cannot) { %>
  <form method="post" action="<%= here %>#problem" class="form">
    <div class="field">
      <label for="body">Your comment</label>
      <textarea id="body" name="body" rows="5" maxlength="<%= longest %>" required aria-describedby="body-help"><%= c.typed %></textarea>
      <p class="help" id="body-help">Everyone sees it under the name <%= c.me.name %>.<% if (c.first) { %> Your first comment waits until someone here approves it.<% } %></p>
    </div>
    <p class="buttons"><button class="button button-primary">Send comment</button> <a href="/account">Your account</a></p>
  </form>
  <% } else if (c.me) { %>
  <p class="comment-note"><%= c.cannot %> <a href="/account">Your account</a></p>
  <% } else { %>
  <p class="comment-note">
    <% if (c.login) { %><a href="/account/sign-in?next=<%= here %>">Sign in</a> as <code><%= c.login.email %></code> with the password <code><%= c.login.password %></code> to comment in this demo.
    <% } else { %>
    <a href="/account/sign-in?next=<%= here %>">Sign in</a><% if (c.openings) { %> or <a href="/account/sign-up?next=<%= here %>">make an account</a><% } %> to comment.
    <% if (!c.openings) { %>New accounts aren't open at the moment.<% } %>
    <% } %>
  </p>
  <% } %>
</section>
