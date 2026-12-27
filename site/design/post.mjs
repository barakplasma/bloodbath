#!/usr/bin/env node
// Renders a blog post's link preview image, cards/<slug>.html, to pb_pages/(main)/blog/img/<slug>-social.png (1200x630)
// with headless Chrome. The post names it in its front matter: `image: /blog/img/<slug>-social.png`.
//
//   node site/design/post.mjs <slug>
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const CHROME = process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const design = fileURLToPath(new URL('.', import.meta.url))

const fail = (msg) => {
  console.error(msg)
  process.exit(1)
}

const slug = process.argv[2]
if (!slug) fail('usage: node site/design/post.mjs <slug>')
const card = join(design, 'cards', `${slug}.html`)
if (!existsSync(card)) fail(`no card ${card}`)

const out = join(design, '../pb_pages/(main)/blog/img', `${slug}-social.png`)
const profile = mkdtempSync(join(tmpdir(), 'post-card-'))
console.log(`rendering ${card}`)
const run = spawnSync(
  CHROME,
  ['--headless=new', '--disable-gpu', '--hide-scrollbars', '--force-device-scale-factor=1', '--window-size=1200,630',
    '--virtual-time-budget=8000', '--allow-file-access-from-files', `--user-data-dir=${profile}`, `--screenshot=${out}`,
    pathToFileURL(card).href],
  { timeout: 60_000, encoding: 'utf8' }
)
rmSync(profile, { recursive: true, force: true, maxRetries: 5 })
if (run.error || run.status !== 0) fail(`Chrome failed: ${run.error || run.stderr}`)
console.log(`wrote ${out}\nfront matter: image: /blog/img/${slug}-social.png`)
