---
title: Web and Node APIs in your hooks
description: PocketOne hooks now have fetch, streams, WebCrypto and many of Node's built-in modules, so npm packages like pdfkit, axios and jsonwebtoken run in your app.
date: 2026-12-27
author: Ben Allfree
tags: JSVM, QuickJS, npm
---

PocketOne could already import npm packages, but a lot of them didn't get far. `jsonwebtoken` stopped because there was no `buffer` module, `pdfkit` wanted `module`, and `openai` was looking for `Response`. Packages written for servers expect Node's modules or the web's APIs to be there.

Now they are, in hooks and in page code. All three of those packages run, and you can use the same APIs in your own code.

## fetch

`fetch` works the way it does in browsers and Node:

```ts
// pb_hooks/repo.pb.ts
routerAdd("GET", "/repo/{name}", async (e) => {
  const name = encodeURIComponent(e.request.pathValue("name"))
  const res = await fetch(`https://api.github.com/repos/pocketonehq/${name}`, {
    signal: AbortSignal.timeout(5000), // give up after 5 seconds
  })
  if (!res.ok) return e.json(502, { error: `GitHub answered ${res.status}` })

  const repo = await res.json()
  return e.json(200, { name: repo.full_name, language: repo.language })
})
```

```bash
curl http://127.0.0.1:8090/repo/pocketone
# {"name":"pocketonehq/pocketone","language":"Go"}
```

Your app answers other requests while this one waits.

The other web standards are globals too, including `FormData`, `URL`, `TextDecoder`, `WebSocket`, web streams and `crypto.subtle`. [Web and Node APIs](/docs/quickjs/web-apis) has a page for each kind of job.

## Node's modules

You can `import` or `require()` Node's `fs`, `path`, `crypto`, `stream`, `zlib`, `util`, `events` and more, with or without `node:` in front. This cron job downloads a file every night, compresses it on the way, and saves it in `pb_data`:

```ts
// pb_hooks/docs-copy.pb.ts
import { createWriteStream } from "node:fs"
import path from "node:path"
import { Readable } from "node:stream"
import { pipeline } from "node:stream/promises"
import { createGzip } from "node:zlib"

cronAdd("docs-copy", "0 3 * * *", async () => {
  const res = await fetch("https://pocketone.dev/llms-full.txt")
  if (!res.ok) throw new Error(`the download answered ${res.status}`)

  const file = path.join($app.dataDir(), "docs.txt.gz")
  await pipeline(Readable.fromWeb(res.body!), createGzip(), createWriteStream(file))
})
```

The file goes through in pieces, so a large one never has to fit in memory.

## npm packages

Install a package next to `pb_hooks` and import it. There's no build step.

```bash
npm install pdfkit
```

This one makes a PDF for each new record in an `invoices` collection and saves it in the record's `pdf` file field:

```ts
// pb_hooks/invoices.pb.ts
import PDFDocument from "pdfkit"
import { buffer } from "node:stream/consumers"

onRecordCreate(async (e) => {
  const doc = new PDFDocument()
  doc.fontSize(24).text(`Invoice for ${e.record.getString("customer")}`)
  doc.fontSize(14).text(`Total: $${e.record.getFloat("total").toFixed(2)}`)
  doc.end()

  const pdf = await buffer(doc)
  e.record.set("pdf", $filesystem.fileFromBytes(pdf, "invoice.pdf"))
  await e.next.async()
}, "invoices")
```

`axios`, `jose`, `csv-parse`, `joi` and `uuid` run too. The [npm page](/docs/quickjs/npm) lists the packages PocketOne is tested with.

## What doesn't run

- **Database drivers** like `pg`, `mysql2` and `ioredis`. They need raw network connections, and Node's `net` and `tls` aren't there.
- **Packages with native code,** like `sharp`, `bcrypt` and `better-sqlite3`.
- **Servers** like `express`. Use `routerAdd` or [Pages](/docs/pages).
- **Anything that needs `Intl`.** QuickJS doesn't have it.

A Node module that PocketOne doesn't have still loads, because plenty of packages mention one and never use it. If yours does use it, the error says what's missing, like `net.connect isn't available in PocketOne`. [Node's modules](/docs/quickjs/node-modules) lists what each one has.

## Workers

Your app's JavaScript runs one piece at a time, so a handler that computes for three seconds holds up everyone else. You can move that work to a `Worker`, which has its own thread:

```ts
// pb_hooks/lib/primes.ts
self.onmessage = (e: MessageEvent<number>) => {
  let count = 0
  for (let n = 2; n <= e.data; n++) {
    let prime = true
    for (let d = 2; d * d <= n; d++) if (n % d === 0) { prime = false; break }
    if (prime) count++
  }
  postMessage(count)
}
```

```ts
// pb_hooks/primes.pb.ts
routerAdd("GET", "/primes", async (e) => {
  const worker = new Worker("lib/primes.ts") // a path from pb_hooks
  const count = await new Promise((resolve, reject) => {
    worker.onmessage = (event) => resolve(event.data)
    worker.onerror = (event) => reject(event.error)
    worker.postMessage(1_000_000)
  })
  return e.json(200, { count })
})
```

A worker can `fetch`, read files and import packages, but it has no `$app`. Read your records first and send it what it needs. There's more in [Workers](/docs/quickjs/workers).

## If you use $wasm

The WASM extension and its `$wasm` are gone. The engine has the standard `WebAssembly` API and `node:wasi` now, and you can import the same `.pb.wasm` files directly:

```ts
// pb_hooks/notes.pb.ts
import { run } from "./markdown.pb.wasm"

onRecordCreate((e) => {
  e.record.set("html", run(e.record.getString("body")))
  e.next()
}, "notes")
```

Before you upgrade:

- Replace `await $wasm.run.async("markdown", text)` with `run(text)`. If the program takes and returns JSON, import `runJSON` and pass it an object.
- Remove the `wasm` section from `pocketone.yaml` if you have one. The app won't start with it.
- A program now runs on your app's JavaScript thread, so put a slow one in a worker.

The [WebAssembly docs](/docs/quickjs/webassembly) cover the rest.

All of this is in PocketOne v0.0.1-alpha.18.
