---
title: Records
description: Find, sort, add, edit and delete records in Superdash.
---

# Records

**Collections** lists your app's collections. Pin the ones you use most with the button at the end of a row. System
collections are folded below. Click a collection to see its records, newest first.

![The orders collection: its records in a table, with a search box and tabs for the schema, rules and API](records.webp)

## Find records

- **Type words** to search every field that isn't hidden.
- **Type a filter** to be exact, such as `state = 'new' && total > 50`. It's the same syntax as in
  [API rules](/docs/api-rules), and fields are suggested as you type.
- **Click a column's name** to sort by it, and choose which columns to show under **Columns**.
- **The clock button** beside the search box has your recent searches.

## Edit a record

Click a record to open it. **New record** adds one.

![An order open in a panel over the list, with an input for each field](record.webp)

Saving goes through your app's API, so validation and your hooks run. Cmd+S (Ctrl+S) saves and keeps the record open. If
someone else changed the same field while you had it open, you're asked before theirs is replaced.

- **Relations** are chosen from a list that opens under their search box.
- **Rich text** has an editor.
- **A place** (a geoPoint field) can be picked on a map.
- **Changes you haven't saved** are kept in the browser, without passwords or files.

The **…** menu duplicates, downloads or deletes the record. Dates are in UTC.

## Several at once

Tick records in the table to delete them or download them as JSON.

## Accounts

A record in an auth collection has more in its **…** menu: send the verification or password reset email, sign the account
out everywhere, or make a token to sign in as it.
