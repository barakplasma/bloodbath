---
title: "Superdash: the admin dashboard for everyone"
description: Superdash is a reimagined dashboard for PocketOne that your app's own users can sign in to. Why I built it, how it works inside, and how to add a page to it.
date: 2026-12-27T01:48:14-08:00
author: Ben Allfree
tags: Superdash, Roles, Pages
image: /blog/img/superdash-social.png
---

PocketOne has a reimagined dashboard called [Superdash](/docs/superdash). It's a fresh take on the PocketBase superadmin, and your app's own users can sign in to it too.

## Why I built it

Most apps end up needing a back office. If you run a shop, somebody has to pack the orders, and that person shouldn't be a superuser.

PocketBase's dashboard is made for superusers. You can extend it with JavaScript of your own, but the only people who can sign in are the ones who can already see and change everything. So for everybody else you build a separate admin app, with its own sign-in, menus, tables and forms, before you get to the screen you actually wanted.

I wanted that part to be done already, so you'd only write the screen.

## What your users see

This is what a packer sees when they sign in to the shop:

![A staff member's dashboard: the sidebar has only Home and Packing, and the page lists four orders, each with a Mark as sent button](/docs/superdash/packing.webp)

They get the pages you opened to them and nothing else. The address of any other page is a 404 for them.

You decide which accounts can sign in. Every auth collection has a [**Superdash** switch](/docs/superdash/your-users) on its Sign-in tab, and it works as soon as you save it. It uses the ways of signing in that the collection already has, so passwords, one-time passwords, OAuth2 and MFA all work.

## What you see

A superuser signs in at the same place and gets the whole app:

![Superdash's home page for a superuser: what needs doing, the last day's requests, the collections and the newest records](/docs/superdash/home.webp)

Collections, API rules, logs, backups and settings are all there. So are a [SQL console](/docs/superdash/database) and a diagram of how your collections relate.

![A diagram of the shop's collections, with lines between the ones that relate](/docs/superdash/diagram.webp)

## How it works

Superdash is a [Pages](/docs/pages) site. Each screen is a file in a folder, and it's rendered on the server by the same QuickJS engine that runs your hooks. There's no build step, so when you save a page you reload the browser and it's there.

I built Superdash's own screens that way too. The collections list and the log viewer are folders of page files, like the ones you'd write.

### Folders from three places

Superdash collects page folders from three places:

1. Its own, for PocketBase's features.
2. Your extensions'. The Stripe extension comes with a Stripe page, so an app with Stripe has that page in Settings and an app without it doesn't.
3. Your app's, in `pb_pages/_superdash/`.

They're served as one site. If two of them have the same file, your app's is used, so you can replace one of Superdash's screens with your own by putting a file at the same path.

### Who can open what

Each folder says who may open it. Superdash checks that before any page in the folder runs, and it leaves the folder out of the sidebar for everyone else. A folder that doesn't say is for superusers only.

The data has its own check. A page reads and writes through `ctx.pb()`, which is the PocketBase JS SDK signed in as whoever is looking at the page. Your API rules and request hooks apply, the same as they do for your app's front end. If you open a page to the wrong people by mistake, the rules still decide which records they get.

### PocketBase's dashboard is still there

Superdash answers requests under `/_/` before they reach PocketBase's dashboard, so I didn't have to change PocketBase's code for it. PocketBase's dashboard stays the default, and each superuser picks the one they want.

## Adding a page

The packing screen is three files. This one puts it in the sidebar and says who can open it:

```ts
// pb_pages/_superdash/packing/+superdash.ts
export default {
  menu: [{ heading: 'Packing', icon: 'package', tabs: [{ label: 'Orders to pack' }] }],
  allow: (ctx) => ctx.auth.isSuperuser() || ctx.auth.collection().name === 'staff',
} satisfies superdash.Options
```

This one loads the orders, and handles the button:

```ts
// pb_pages/_superdash/packing/index.ts
export default {
  load(ctx) {
    const orders = ctx.pb().collection('orders')
    return { orders: orders.getFullList({ filter: 'state != "sent"', sort: 'number' }) }
  },
  post(ctx) {
    const id = ctx.req.event.request!.postFormValue('id')
    ctx.pb().collection('orders').update(id, { state: 'sent' })
    return ctx.res.redirect('/_/packing', { status: 303, flash: 'Marked as sent.' })
  },
} satisfies pages.Handlers
```

The third is the template with the table, and Superdash has the parts for it. The same `ui.table`, `ui.button` and `ui.badge` that I use are there for your pages, so they match the rest. [Add your own pages](/docs/superdash/your-pages) has the whole example, including the API rule that goes with it.

## Roles

That page is open to everyone on the staff. When people have different jobs, you can use [roles](/docs/superdash/roles), which are new in PocketOne too.

Instead of `allow`, your page lists what people can do there, with a name for your code and a few words for whoever hands out the roles:

```ts
// pb_pages/_superdash/packing/+superdash.ts
export default {
  menu: [
    {
      heading: 'Packing',
      icon: 'package',
      tabs: [{ label: 'Orders to pack' }],
    },
  ],
  scopes: {
    'orders:pack': 'Pack orders and mark them sent',
    'orders:cancel': 'Cancel orders',
    'orders:refund': 'Refund orders',
  },
} satisfies superdash.Options
```

That's all it takes for them to show up in Superdash. There you make a role, tick what it can do, and give it to people:

![Editing the Packer role in Superdash, with Pack orders ticked, and Cancel orders and Refund orders not](/blog/img/superdash-role.webp)

Anyone with one of those scopes can open the page. For the rest, your code checks the scope and never the role:

```ts
if (!$scopes.can(ctx.auth, 'orders:refund')) throw ctx.httpError(403)
```

An API rule can check it too:

```
@request.auth.scopes ?= "orders:pack"
```

If you want packers to cancel orders as well, you tick a box and save. They can do it from their next click, and your code stays the same.

API tokens and OAuth use the same scopes. A packer can connect an AI agent and let it pack orders without letting it cancel them.

## Trying it

Open your dashboard at `/_/`. You can switch right from the login form, with **Try the new Superdash!** under the button:

![PocketBase's superuser login, with the link Try the new Superdash! under the Login button](/blog/img/superdash-from-login.webp)

If you're already signed in, the same link is at the top:

![PocketBase's dashboard, with the link Try the new Superdash! in the bar at the top](/blog/img/superdash-try-it.webp)

To [switch back](/docs/superdash/switch-back), open the menu under your email and click **Go back to the old superadmin**:

![Superdash with the menu under the account's email open, and Go back to the old superadmin in it](/blog/img/superdash-switch-back.webp)

It's an early version, and PocketBase's dashboard still has the better rich text editor.

It ships in the next PocketOne alpha.
