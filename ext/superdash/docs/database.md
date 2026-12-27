---
title: Database tools
description: See how your collections relate, move them between apps, and run SQL, in Superdash.
---

# Database tools

## Overview

A diagram of the collections, with a line from each relation to the collection it points to. **Rules** shows every
collection's API rules in one table.

![A diagram of a shop's collections: orders point to users and products, and products to categories](diagram.webp)

## Import and export

**Export** downloads the collections you choose as JSON, without their records. **Import** takes such a file and shows every
change before it's made. If a change would delete data, you have to tick that first.

To copy the records too, make a [backup](operations.md#backups).

## SQL console

Runs a query and shows the result, which you can download as CSV.

![A query that counts the orders for each product, with its result below](sql.webp)

It asks before it runs a query that may change something. Your recent queries are kept.
