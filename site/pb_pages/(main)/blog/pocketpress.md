---
title: "PocketPress: a blog and CMS starter kit"
description: PocketPress is a starter kit for a blog with pages, comments and staff accounts. You can sign in to the demo at pocketpress.dev and try it.
date: 2026-12-27T23:21:31-08:00
author: Ben Allfree
tags: PocketPress, Starter kits, Pages
image: /blog/img/pocketpress-social.png
---

I wanted a working demo of what [Superdash](/blog/superdash) can do, and a blog seemed like a good one, because the people who write for it shouldn't all be superusers. It turned into a CMS called PocketPress, and it's now one of PocketOne's [starter kits](/docs/starters/pocketpress).

There's a public demo at [pocketpress.dev](https://pocketpress.dev). The logins are at the top of every page, so you can sign in and change things:

![The demo's home page. A bar at the top lists the admin, editor, author and reader logins and says when the demo resets](/blog/img/pocketpress-home.webp)

It deletes everyone's changes every hour and puts its own posts back.

## Writing a post

The editor has headings, lists, pictures, code and links, and you can preview a post before it's published. You can also give it a publish date in the future.

![A post open in the editor, with its publish date, author and cover picture beside the text](/blog/img/pocketpress-editor.webp)

Pages use the same editor. They can also have sections, columns and buttons, and you choose which pages are in the menu. Either a page or the blog can be your home page.

## Who can do what

PocketPress comes with three roles:

- An **author** writes posts and sends them for review.
- An **editor** can change and publish anyone's posts, and approves comments.
- An **admin** also looks after the pages, the menu and the site's settings.

This is what the author sees in the demo. There's no Pages item in the sidebar, and no Comments tab:

![The author's dashboard, with one post of their own, which is in review](/blog/img/pocketpress-author.webp)

The API has the same rules, so an author can't publish a post by calling it directly. You can change what a role may do, or add another one, in the dashboard. [Roles](/docs/superdash/roles) explains how they work, and I wrote a post about [scopes and roles](/blog/scopes-and-roles).

The screens are in PocketBase's dashboard too, so your staff can use [either one](/blog/same-screens-in-both-dashboards).

## Comments

Readers can make an account and comment on posts. Their first comment waits until someone approves it, and after that their comments appear right away. New accounts are confirmed by email, so your app needs a way to send it.

In the demo you can comment with the reader login. Making new accounts is turned off there, because the demo doesn't send email.

## Writing with an agent

PocketPress has MCP tools for its posts, pages, pictures and menu. You connect an MCP client to `/mcp` on your site and sign in with a staff account, and the client can do what that account can do. If you give it an author account, somebody still has to publish what it writes.

This works in the demo as well, at `https://pocketpress.dev/mcp`.

## Make your own

You need PocketOne alpha.18 or newer:

```bash
pocketone pages create myblog --starter pocketpress
cd myblog
pocketone superuser upsert you@example.com your-password --dir ./pb_data
pocketone serve --dir ./pb_data
```

Your site is at `http://127.0.0.1:8090`, and you sign in at `http://127.0.0.1:8090/_/`.

The kit is a folder of TypeScript files and templates, and there's no build step. You can change any of it, including the screens in the dashboard. The [PocketPress docs](/docs/starters/pocketpress) cover the themes, adding your own blocks, and using it as a headless CMS.

If you try the demo and something doesn't work, please tell me in [GitHub Discussions](https://github.com/pocketonehq/pocketone/discussions).
