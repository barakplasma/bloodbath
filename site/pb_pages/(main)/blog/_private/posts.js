/**
 * Blog helpers. Every `*.md` file next to `blog/index.ejs` is a post; its
 * frontmatter (title, description, date with its time, author, tags) drives the
 * listing.
 * Drop in a new file and it shows up. No build, no registry.
 */
// ctx.pagesDir is the pb_pages folder; hosts on an older ext/pages lack it, and there pb_pages sits next to pb_hooks
const blogDir = (ctx) => `${ctx.pagesDir || `${__hooks}/../pb_pages`}/(main)/blog`

const MONTHS = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
]

// A post's date is when it was published, with its UTC offset: 2026-12-27T21:33:54-08:00. The day shown is the one
// written there, whatever the server's time zone; the order is the moment in time.

/** "2026-11-08T05:30:24-08:00" -> "2026-11-08", for <time datetime> */
const isoDate = (value) => String(value || '').slice(0, 10)

/** "2026-11-08T05:30:24-08:00" -> "November 8, 2026" */
const formatDate = (value) => {
  const [year, month, day] = isoDate(value).split('-').map(Number)
  return `${MONTHS[month - 1]} ${day}, ${year}`
}

/** "a, b" -> ['a', 'b'] */
const splitTags = (value) =>
  String(value || '')
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean)

/** About 220 words a minute, rounded up, at least 1. */
const readingTime = (text) => {
  const words = String(text || '')
    .replace(/```[\s\S]*?```/g, ' ')
    .split(/\s+/)
    .filter(Boolean).length
  return Math.max(1, Math.ceil(words / 220))
}

/** Minimal frontmatter reader: `key: value` lines between --- fences. */
const parse = (raw) => {
  const m = raw.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/)
  const attrs = {}
  if (!m) return { attrs, body: raw }
  m[1].split(/\r?\n/).forEach((line) => {
    const i = line.indexOf(':')
    if (i < 1) return
    const key = line.slice(0, i).trim()
    attrs[key] = line
      .slice(i + 1)
      .trim()
      .replace(/^(['"])(.*)\1$/, '$2')
  })
  return { attrs, body: m[2] }
}

/** All posts, newest first. */
const list = (ctx) =>
  $os
    .readDir(blogDir(ctx))
    .filter((e) => !e.isDir() && e.name().endsWith('.md'))
    .map((e) => {
      const name = e.name()
      const { attrs, body } = parse(
        toString($os.readFile(`${blogDir(ctx)}/${name}`))
      )
      return {
        slug: name.replace(/\.md$/, ''),
        title: attrs.title || name,
        description: attrs.description || '',
        author: attrs.author || '',
        published: Date.parse(attrs.date),
        date: isoDate(attrs.date),
        dateLabel: formatDate(attrs.date),
        tags: splitTags(attrs.tags),
        minutes: readingTime(body),
      }
    })
    .sort(
      (a, b) => b.published - a.published || a.title.localeCompare(b.title)
    )

module.exports = { list }
