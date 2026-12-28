---
title: Superdash - the admin dashboard for everyone
nav: Superdash
description: A fresh take on the PocketBase superadmin, with pages you create for your end-user admins as well as for yourself.
path: /docs/superdash
section: Dashboard
discussion: "pocketone.dev/docs/features/superdash"
---

# Superdash - the admin dashboard for everyone

Superdash is a fresh take on the PocketBase superadmin. It's an extensible framework that lets you create pages for your
end-user admins as well as for you, the superadmin.

## For your users

Give your staff, customers or members screens of their own, such as orders to pack or posts to edit. This is all a shop's
packer sees:

![A staff member's dashboard: the sidebar has only Home and Packing, and the page lists four orders, each with a Mark as sent button](packing.webp)

You write what's inside each page and say who may open it. Superdash has the sign-in, the sidebar, and the buttons, tables and
forms to build with. [Add your own pages](your-pages.md) makes this one, step by step.

## For superusers

Superusers see the whole app, along with the pages you and your extensions add for them.

![Superdash's home page for a superuser: what needs doing, the last day's requests, the collections and the newest records](home.webp)

| In the sidebar | What you do there |
|---|---|
| **Home** | See what needs doing, the last day's requests and the newest records |
| **Collections** | Edit [records](records.md), and change a collection's [fields, API rules and sign-in options](collections.md) |
| **Database** | See how collections relate, import and export them, and [run SQL](database.md) |
| **Logs**, **Backups**, **Scheduled jobs** | [Look after the running app](operations.md) |
| **Settings** | [Set up](settings.md) the app, its superusers, mail, requests and file storage |

The pictures in this section are of an app without other extensions. Yours also has pages for the ones it uses, such as
[Bulk mail](../../bulkmail/docs/index.md) and [AI](../../llm/docs/index.md).

## Find your way

- **Go to…**, at the top of the sidebar or with Cmd+K (Ctrl+K), finds any page or collection by name.
- **Records, log entries and forms open in a panel** over their list. The button at the panel's top opens it as a page of
  its own.
- **Light, Dark and Auto** are in the menu under your name or email, at the bottom of the sidebar. The choice is for this browser,
  and Auto follows the computer.
