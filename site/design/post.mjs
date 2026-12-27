#!/usr/bin/env node
// Makes a blog post's link preview image from its title: writes pb_pages/(main)/blog/img/<slug>-social.png and sets
// `image:` in the post's front matter. Run it again after changing the title.
//
//   node site/design/post.mjs <slug>
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const CHROME = process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const design = fileURLToPath(new URL('.', import.meta.url))
const blog = join(design, '../pb_pages/(main)/blog')

const fail = (msg) => {
  console.error(msg)
  process.exit(1)
}

const slug = process.argv[2]
if (!slug) fail('usage: node site/design/post.mjs <slug>')
let file = join(blog, `${slug}.md`)
if (!existsSync(file)) fail(`no post ${file}`)
let raw = readFileSync(file, 'utf8')
// An extension's post is a copy: its own file is the one to edit
const source = raw.match(/^source: "?([^"\n]+)/m)
if (source) {
  file = join(design, '../..', source[1])
  raw = readFileSync(file, 'utf8')
}
const front = raw.match(/^---\n([\s\S]*?)\n---\n/)
const line = front?.[1].match(/^title:\s*(.+)$/m)
if (!line) fail(`${file} has no title in its front matter`)
const title = line[1].trim().replace(/^(['"])(.*)\1$/, '$2')

const out = join(blog, 'img', `${slug}-social.png`)
const url = pathToFileURL(join(design, 'post.html'))
url.searchParams.set('title', title)
const profile = mkdtempSync(join(tmpdir(), 'post-card-'))
console.log(`rendering "${title}"`)
const run = spawnSync(
  CHROME,
  ['--headless=new', '--disable-gpu', '--hide-scrollbars', '--force-device-scale-factor=1', '--window-size=1200,630',
    '--virtual-time-budget=8000', '--allow-file-access-from-files', `--user-data-dir=${profile}`, `--screenshot=${out}`, url.href],
  { timeout: 60_000, encoding: 'utf8' }
)
rmSync(profile, { recursive: true, force: true, maxRetries: 5 })
if (run.error || run.status !== 0) fail(`Chrome failed: ${run.error || run.stderr}`)

const image = `image: /blog/img/${slug}-social.png`
const next = /^image:.*$/m.test(front[1]) ? front[1].replace(/^image:.*$/m, image) : `${front[1]}\n${image}`
writeFileSync(file, raw.replace(front[1], () => next))
console.log(`wrote ${out}\nset ${image} in ${file}`)
if (source) console.log('now run site/sync')
