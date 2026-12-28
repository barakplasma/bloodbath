---
title: Let your users in
description: Choose which of your app's accounts can sign in to Superdash and the classic dashboard, from the dashboard or a migration.
---

# Let your users in

Superusers can always sign in. You can let in the accounts of any of your auth collections, as many as you like. For each
one, such as `staff`:

1. Open **Collections**, then **staff**, then its **Sign-in** tab.
2. Turn on **Superdash** and click **Save**.

![The staff collection's Sign-in tab, with the Superdash switch on at the bottom](let-in.webp)

They can sign in at `/_/login` right away. They don't see the superusers' pages, only the ones you open to them:
[Add your own pages](your-pages.md) shows how. Turning the switch off signs them out.

There's one form for everyone. Superdash tries the superusers first, then each collection in the order you let them in.

## In the classic dashboard

The same people can use the classic dashboard. **Settings > Extensions > Superdash** there has the switch for each collection.

They can sign in with the form at `/_/`, or go there from Superdash with **Go to the classic dashboard**, in the
menu under their name. They get the collections that their [roles](/docs/superdash/roles) and your API rules let them list:

![The classic dashboard signed in as Grace, an author: one collection, posts, with her two posts and a New record button](classic-user.webp)

If your app has [screens of its own](your-pages.md#in-the-classic-dashboard) that they may open, they get those instead of
Collections.

In Collections, they can add, change and delete what the rules allow. A record they can't change opens to read. Settings, logs, the
collections' own options and the extensions' screens stay with superusers, and so do hidden fields.

A page you add to Superdash isn't in the classic dashboard. You can
[add one there too](your-pages.md#in-the-classic-dashboard).

## From a migration

If a migration creates the collection, it can let its accounts in too, so a new copy of the app starts that way:

```js
app.save(staff)
$kv.set('_superdash/sign-in', [staff.id])
```

The value is the whole list of collections that may sign in. To let in another one later, add it to the list:

```js
$kv.set('_superdash/sign-in', [...($kv.get('_superdash/sign-in') ?? []), partners.id])
```
