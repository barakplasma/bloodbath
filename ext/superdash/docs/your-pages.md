---
title: Add your own pages
description: Add a page to Superdash for superusers or your own users, with a sidebar item, a table and a button.
---

# Add your own pages

Your app can have pages of its own in Superdash. Superdash draws the sidebar, the title and the sign-in, and you write what's
inside. This one shows a shop's staff the orders they have to pack, and lets them mark each as sent.

![A staff member's dashboard: the sidebar has only Home and Packing, and the page lists four orders, each with a Mark as sent button](packing.webp)

It uses an `orders` collection with the fields `number` (text), `total` (number) and `state` (`new`, `packed` or `sent`), and
an auth collection called `staff`.

## 1. Put it in the sidebar

A folder in `pb_pages/_superdash/` is a set of pages, and its name is their address: this one is `/_/packing`.

```ts
// pb_pages/_superdash/packing/+superdash.ts
export default {
  menu: [{ heading: 'Packing', icon: 'package', tabs: [{ label: 'Orders to pack' }] }],
  allow: (ctx) => ctx.auth.isSuperuser() || ctx.auth.collection().name === 'staff',
} satisfies superdash.Options
```

`allow` says who may open the pages and see them in the sidebar. Without it, only superusers can. With it, superusers need
to be allowed too.

## 2. Load the orders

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

`ctx.pb()` acts as the person who is signed in, so the collection's API rules decide what they can read and change. `allow`
opens the page and doesn't protect the data. Here, the list, view and update rules of `orders` have to let staff in:

```
@request.auth.collectionName = "staff"
```

## 3. Show them

```html
<!-- pb_pages/_superdash/packing/index.ets -->
<%% const ui = require('ui') -%>
<%%- ui.table({
  columns: [
    'Order',
    { label: 'Total', numeric: true },
    'State',
    { label: 'Done', end: true },
  ],
  rows: data.orders.map((o) => [
    o.number,
    '$' + o.total,
    ui.badge(o.state, 'info'),
    ui.form(
      { method: 'post' },
      ui.button({ label: 'Mark as sent', name: 'id', value: o.id }),
    ),
  ]),
  empty: 'Every order has been sent.',
}) %>
```

`require('ui')` has the dashboard's own buttons, inputs, tables and the rest. Open `/_/kit` as a superuser to see each one
with its code.

## 4. Let staff sign in

Open the `staff` collection, go to its **Sign-in** tab, turn on **Superdash** and save. Staff sign in at `/_/login` and see
only Home and Packing.

## More

- [The Superdash reference](../README.md#add-your-own-pages) has everything a page can do: tabs, titles, links back, and
  replacing one of Superdash's own pages.
- [Pages](../../pages/docs/index.md) explains the files: loading data, templates and forms.
- A coding agent can write these for you with the `pocketone-superdash` [skill](/docs/agents).
