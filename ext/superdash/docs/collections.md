---
title: Collections and rules
description: Change a collection's fields, indexes, API rules and sign-in options in Superdash, and see how to call its API.
---

# Collections and rules

Each collection has tabs for its records, schema, rules and API. Auth collections also have **Sign-in**. **New
collection**, on the Collections page, adds one.

## Schema

![The products collection's fields with their types and options, and its index](schema.webp)

- **Add field** lists the [types](/docs/collections). Click a field to change it. Less common options are under **More
  options**.
- **Drag a field** by its handle to move it, then save the order.
- **Renaming a field** also changes it in the collection's own rules, indexes and sign-in options. Before you save, you see
  the other rules and view queries that will still have the old name.
- **Deleting a field** deletes its data and the indexes on it.
- **The … menu** renames, duplicates or deletes the collection, or deletes all its records.

Each change is saved at once, and becomes a [migration](/docs/migrations) when automigrate is on.

## Rules

The Rules tab says in words who can do what through the API. Click a line to change it.

![The orders collection's rules, with List and search open: superusers only, anyone, or when a filter is true](rules.webp)

[API rules and filters](/docs/api-rules) explains what a rule can use.

## Sign-in

An auth collection's Sign-in tab has a switch for each way to sign in, for multi-factor authentication, for the login
alert, and to [let its accounts sign in to Superdash](open.md#let-your-users-in).

![The users collection's sign-in options: password on, OAuth2, one-time password and MFA off, login alert on](sign-in-options.webp)

- **Add provider** adds an OAuth2 provider, such as Google.
- **Emails** has the text of each email the collection sends, and sends you one as a test.
- **Tokens** has how long each kind of token lasts, and can end every token of a kind.

## API

The API tab shows how to call the collection: who may make each call, with code for JavaScript, Dart and curl.

![The API tab for orders: the rule for listing them, and the JavaScript to do it](api.webp)

## Protect a live app

**Hide collection controls**, in **Settings > General**, hides everything that changes, imports or exports collections, and
asks you to unlock a record before you change it.
