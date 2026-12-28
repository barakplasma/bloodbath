---
title: "PocketPress"
description: "A blog and CMS starter kit: a public site in three themes, and a dashboard where staff accounts write posts and pages, with roles, drafts, review, previews and a picture library."
path: /docs/starters/pocketpress
section: Kits
nav: "PocketPress"
---

# PocketPress

Its files are in [`ext/pages/starters/pocketpress`](https://github.com/pocketonehq/pocketone/tree/main/ext/pages/starters/pocketpress). See every [starter kit](../../docs/index.md).

A blog and CMS. The public site has a home page, pages and a blog in one of three themes. People write it in the dashboard at `/_/`, PocketBase's own or Superdash, with staff accounts that can't reach the rest of the app.

It has drafts, review and scheduled posts, previews, a block editor, a picture library, a menu, an RSS feed, a sitemap and tools for agents over MCP. Templates are `.ets` and code is `.ts`, so there's no build step.

```bash
pocketone pages create myblog --starter pocketpress
cd myblog
pocketone superuser upsert you@example.com your-password --dir ./pb_data
pocketone serve --dir ./pb_data
```

It needs a PocketOne release that lists `pocketpress` in `pocketone pages starters`. The site is at http://127.0.0.1:8090, and you sign in at http://127.0.0.1:8090/_/.

Run `serve` in the `myblog` folder, with `--dir ./pb_data`. Without it, a `pocketone` started by its path, such as `~/Downloads/pocketone`, looks for `pb_data` beside itself.

A new site starts with a few posts, pages and pictures. They're ordinary content: edit or delete them. "Introducing PocketPress" is the guide for the people who write.

## Accounts and roles

A superuser adds accounts in the `staff` collection and gives each a role in **Settings > Roles**, under **People**. A new site has three roles:

| Scope | Lets an account | Admin | Editor | Author |
|---|---|---|---|---|
| `posts:own` | write posts, and edit its own until they're published | | | yes |
| `posts:all` | write posts, and edit everyone's | yes | yes | |
| `posts:publish` | publish and unpublish the posts it may edit, and edit them once published | yes | yes | |
| `pages` | edit pages, the menu and the site's settings | yes | | |
| `comments` | approve, hide and delete comments, and block readers | yes | yes | |

Anyone who may write posts or edit pages can upload pictures. With `posts:all` or `pages` an account can change and delete all pictures, otherwise only its own. An account with no role can sign in, but has none of these screens.

An admin is a staff account, not a superuser. Only superusers reach the rest of the dashboard, accounts and roles included.

Change what a role may do, or make another one, in **Settings > Roles**. The code checks scopes and never a role's name, so a change there needs no change in the code. For authors who publish their own posts, tick **Publish and unpublish the posts they may edit** for the Author role.

PocketPress needs PocketOne's roles and scopes extensions, which are on by default. Its first start fails with `roles: {enabled: false}` or `scopes: {enabled: false}` in `pocketone.yaml`. If you turn one off later, only superusers can write, and staff accounts can do nothing in the dashboard or the API. Readers can still comment, and superusers approve.

The API rules in `pb_migrations/1798200000_pocketpress.js` and the hooks in `pb_hooks/pocketpress.pb.ts` enforce this, for the dashboard and for the REST API.

Staff sign in at the same address, and can use either dashboard. Both have **Posts** and **Pages**, with the same editor. The switch that lets staff in is on in a new site. It's under **Settings > Extensions > Superdash**.

## Comments

Readers make an account at `/account/sign-up` and comment on posts. They type their email address, open the link that is sent to it, and choose a name and a password. The site shows the name, and never the address.

- A reader's first comment waits for approval. Once one of theirs is on the site, the next ones appear at once. The staff's own appear at once too: they sign in at `/account/sign-in` with their staff account, and their comments say "Staff".
- A comment is plain text of up to 2,000 characters. Addresses in it aren't links, and there are no replies to a comment.
- Readers can delete their comments. In their account they change their name and password, remove a provider they sign in with, or delete the account with its comments.
- A reader's new password signs out every other browser and ends their API tokens and connected apps. Set with the link in an email, it also removes their sign-in with GitHub, Google and others. Signing in with one adds it again if it has the same address.
- **Posts > Comments** in the dashboard has the comments that are waiting, shown and hidden, for accounts with the `comments` scope. Blocking a reader hides everything they wrote and stops them from commenting. When a blocked reader deletes the account, the app keeps a keyed hash of the address and the date, so a new account with that address is blocked too. **Unblock**, under **Blocked readers**, deletes it.
- Turn comments off for the site in **Pages > Site**, or close them in a post's form. A closed post keeps showing the ones it has.

Readers are in the `users` collection, and staff in `staff`. A reader can't sign in to the dashboard.

### Email

New accounts need email. The app sends it through the SMTP server in **Settings > Sender and server**, or through a provider of [`mail.fallback/v1`](https://pocketone.dev/docs/contracts/mail.fallback/v1). In dev mode the mail trap catches it. When there's no way to send, sign-up is closed, and the dashboard says so. Readers who have an account can still sign in and comment.

The links in the emails start with the application URL in **Settings > General**, so set it to your site's address.

### GitHub, Google and others

Turn on OAuth2 for the `users` collection and add a provider there, with `https://your-site/account/provider/done` as the redirect URL. Its button then appears on the sign-in and sign-up pages. These accounts need no email from your app.

### Limits

| What | How many |
|---|---|
| Comments by one reader | 5 in 10 minutes, 30 a day |
| Comments from one visitor's address | 10 in 10 minutes |
| New accounts from one visitor's address | 5 an hour, and 20 for an IPv6 /48 |
| Requests for a new password from one visitor's address | 5 an hour, and 20 for an IPv6 /48 |
| Failed sign-ins from one visitor's address | 8 in 10 minutes for one account, 20 for all |
| Emails to one person | 3 an hour, 5 a day |
| Emails to all readers together | 100 an hour, and another 100 for new passwords |
| Changes of a reader's name | 5 a day |

An IPv6 /64 counts as one visitor. `ann+blog@example.com` and `ann@example.com` count as one person for emails, and can each have an account. Accounts with the `comments` scope have no limit on comments, except in a demo. The numbers are in `pb_hooks/pocketpress/comments-limits.ts`.

Behind a proxy, name the header with the visitor's address in **Settings > Requests**, under the trusted proxy. Otherwise every visitor counts as one, and **Posts > Comments** says so. An account nobody confirms is deleted after a week.

## Use it from an agent

An agent can run the site through the app's MCP server, at `/mcp`: write, edit, review, schedule, publish and delete posts and pages, upload pictures, and change the menu and the settings. It's on in every new site. An agent signs in as one of your accounts, and may do what that account may do in the dashboard.

To connect one, give your MCP client the address `https://your-site.example.com/mcp` ([Connect an MCP client](../../../../mcp/docs/index.md#connect-an-mcp-client)). It opens your site in the browser. Choose the **staff** tab, sign in with a staff account and click **Allow** with **Full access** selected.

For a client that can't open a browser, make an API token for the account and send it as `Authorization: Bearer …`:

```bash
TOKEN=$(curl -s -X POST https://your-site.example.com/api/collections/staff/auth-with-password \
  -H 'content-type: application/json' -d '{"identity":"ann@example.com","password":"…"}' | jq -r .token)
curl -s -X POST https://your-site.example.com/api/_c/api-tokens/v1 \
  -H "Authorization: $TOKEN" -H 'content-type: application/json' -d '{"name":"My agent","ttl":7776000}'
```

`ttl` is in seconds. Without it the token doesn't end. A superuser sees and revokes every connection and token in **Settings > Access > API tokens**. Changing an account's password doesn't end them.

Give an agent an account of its own with the Author role, and nothing it writes is on the site until someone publishes it.

- The tools have names that start with `press_`. They're in `pb_hooks/pocketpress/mcp.ts`.
- Agents also get a skill, which tells them how to write for the site and to ask before they publish or delete. Change it to say how your site should sound: `pb_hooks/pocketpress/skill/SKILL.md`.
- A picture is uploaded as a file. The site never fetches one from a web address.

To turn it off, set `mcp: {enabled: false}` in `pocketone.yaml`.

### Markdown

Agents read and write a text as Markdown: `##` to `####` headings, lists, quotes, code, links and pictures. The blocks of a page have forms of their own:

```markdown
:::section{background=tint width=wide}
## Two ways to help {align=center}

:::columns
:::column
[Donate](/donate){button}
:::

:::column
[See the dates](/dates){button look=secondary}
:::
:::
:::

:::tip
Bring gloves.
:::

::latest-posts{count=3}
```

Every form is in `pb_hooks/pocketpress/skill/references/markdown.md`. HTML and tables are refused, with the line they're in. A part of a text that Markdown has no form for is a `::block` line, which keeps it as it is.

## Headless

Another site or app can read what's published as JSON, without signing in. Drafts and scheduled posts aren't in it, and neither are the staff's email addresses.

```bash
curl 'https://your-site.example.com/api/collections/posts/records?sort=-published_at&perPage=10&with=markdown,html,author'
curl "https://your-site.example.com/api/collections/pages/records?filter=(slug='about')&with=html"
curl https://your-site.example.com/api/pocketpress/site
```

- `with` adds `markdown`, `html` and `author_name` to each record. With `markdown` or `html`, ask for at most 20 at a time, and for fewer when the texts are long.
- Addresses in a text, such as `/api/files/media/…` for a picture, are on this site. Put the site's address before them.
- `/api/pocketpress/site` has the site's name, tagline, footer, theme, home page and menu.

To write through the same API, sign in as a staff account and send `markdown` instead of `body`. With `if_updated`, the `updated` value you read, a change is refused with a 409 if someone saved the record since:

```bash
curl -X PATCH https://your-site.example.com/api/collections/posts/records/POST_ID -H "Authorization: $TOKEN" \
  -H 'content-type: application/json' -d '{"markdown":"## New\n\nThe whole text.","if_updated":"2027-01-31 17:00:00.000Z"}'
```

## Change a theme

The three themes are in `pb_pages/assets/site.css`. Each is a set of CSS variables under `:root[data-theme="paper"]`, `"ink"` or `"bright"`, with its dark colors in the `prefers-color-scheme: dark` block below them:

```css
:root[data-theme="paper"] {
  --bg: #faf6ee;
  --ink: #2a231d;
  --accent: #8f2f22;
  --body-font: Georgia, serif;
}
```

Put a font's file in `pb_pages/assets/` and add an `@font-face` rule. The site's pages load nothing from other servers. To allow one, add its address to the policy in `pb_pages/+middleware.ts`.

The header, the footer and everything around a page are in `pb_pages/+layout.ets`.

## Add a block

The body of a post or page is saved as JSON, never as HTML. A block of your own needs a change in each of these:

1. `pb_hooks/pocketpress/document.ts`: its name, its attributes, and what can be in it. A body with anything else isn't saved.
2. `pb_hooks/pocketpress/render.ts`: a `case` that returns its HTML. Escape every text and address you put in it, as the other cases do.
3. `pb_pages/assets/site.css`: how it looks.
4. `pb_hooks/pocketpress/markdown.ts`: its Markdown form, once for reading and once for writing. Without one, it's a `::block` line.
5. `editor/src/`: the block itself in `schema.js`, its place in the menu of blocks in `adding.js`, and its settings in `index.js`. Then run `node editor/build.mjs`, which needs Node 20 or later. It writes the editor's files for each dashboard, to `pb_pages/_superdash/media/` and `pb_hooks/pocketpress/classic/`.

To have it in stock content or a script, write the JSON by hand. `pb_hooks/pocketpress/seed/blocks.ts` has short functions for that.

## Run a public demo

Set `POCKETPRESS_DEMO=1` in the app's environment, and the site becomes a demo anyone can sign in to. With any other value, or none, nothing below happens.

**A demo deletes content.** The first request after you turn it on, and the first of every hour after that, deletes every post, page, picture, comment, reader and staff account and puts the stock content back. Use an app made for it.

- Every page shows three logins for the dashboard: an admin, an editor and an author. They're in `pb_hooks/pocketpress/demo.ts`. A fourth, `reader@example.com`, is for commenting, and is in `comments-demo.ts` beside it.
- Only posts, pages, pictures, comments and the site's settings can be changed. Passwords, email addresses, new accounts and API tokens are refused for everyone but superusers.
- The three logins for the dashboard can connect an MCP client. It may do what the login may do in the dashboard, within the limits below, and is signed out at the next reset.
- The app sends no mail at all.
- It holds up to 100 posts, 30 pages and 60 pictures, of up to 2 MB each, and 200 comments.
- Between two resets it takes up to 200 uploads and 64 MB of saved text, however many people are signed in. After that, changes are refused until the next hour.
- A text in Markdown has up to 50,000 characters.
- One visitor, by IP address, gets a quarter of those uploads and saves. Behind a proxy, set its header in **Settings > Requests**. Without it, visitors who come from the proxy's public address share one visitor's part. When the address is a private one, visitors have no part of their own, and only the limits for everyone apply.
- Up to 20 sign-ins with `pocketone login` can wait at the same time, and one visitor can start 10 between two resets. One visitor can write 10 comments in 10 minutes.
- Up to 40 MCP clients can sign in with each login between two resets, 10 of them by one visitor.
- It keeps no request logs. **Logs** in the dashboard stays empty, and the setting stays off if you turn the demo off.
- Search engines are told not to list it.
- Links to most other sites are shown as text.

Superusers can still change everything, within the numbers above. Collections of your own are left alone. Turn on rate limits too, in **Settings > Requests**.

Point-in-time restore keeps 72 hours of changes, which on a busy demo can be a few GB. A demo doesn't need it, so turn it off in `pocketone.yaml`:

```yaml
litestream:
  enabled: false
```

## Hosting

Copy the folder to your server and run `pocketone serve` there. [Going live](../../../docs/deploying.md) has the details.

## Files

```
pocketone.yaml                   a limit on how long the app's own code runs
pb_migrations/                   the collections, their rules, and the stock content
pb_hooks/
  pocketpress.pb.ts              checks on what is saved
  comments.pb.ts                 checks on comments and readers' accounts
  headless.pb.ts                 Markdown in the API, the site's settings and the menu
  mcp.pb.ts                      the tools for agents
  classic.pb.ts                  adds the screens to PocketBase's dashboard
  demo.pb.ts                     what a public demo refuses
  pocketpress/                   code the site and the dashboards share
    classic/                     the screens in PocketBase's dashboard
    document.ts                  the blocks a body can have
    render.ts                    a body as HTML
    markdown.ts                  a body as Markdown, and back
    mcp.ts                       what each tool sends and answers
    skill/                       what agents are told about running the site
    comments*.ts                 comments, readers' accounts and the limits
    demo.ts                      the demo's logins and reset
    seed/                        the stock posts, pages and pictures
pb_pages/
  +layout.ets                    around every page
  index.ets                      the home page
  [slug].ets                     a page
  blog/                          the list of posts, and a post
  account/                       sign-up, sign-in and a reader's account
  feed.xml.ets                   the RSS feed
  assets/                        styles
  _superdash/                    the same screens in Superdash, and the menu of both (+superdash.ts)
editor/                          the editor's source
```
