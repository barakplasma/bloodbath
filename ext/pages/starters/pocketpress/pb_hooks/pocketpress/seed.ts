// The content a new site starts with, and a demo goes back to. It's ordinary content: edit or delete it in the dashboard.
import { media, pictures } from './seed/media'
import { pages } from './seed/pages'
import { posts } from './seed/posts'
import { site } from './seed/site'

export { media }

/**
 * Saves the stock content. Records with its ids are put back as they were; others are left alone. The people are the
 * ids of the staff it's by, which a new site doesn't have yet.
 */
export function loadStock(app: core.App, people: { editor?: string; author?: string } = {}) {
  const put = (collection: string, id: string, values: Record<string, any>) => {
    let r: core.Record
    try {
      r = app.findRecordById(collection, id)
    } catch {
      r = new Record(app.findCollectionByNameOrId(collection), { id })
    }
    r.load(values)
    app.save(r)
  }

  const files = app.newFilesystem()
  try {
    for (const { id, name, alt } of media) {
      let there = false
      try {
        const saved = app.findRecordById('media', id)
        there = saved.getString('file') === name && files.exists(`${saved.baseFilesPath()}/${name}`)
      } catch {}
      const values: Record<string, any> = { alt, uploaded_by: people.editor ?? '' }
      if (!there) {
        values.file = $filesystem.fileFromPath(`${pictures}/${name}`)
        values.file.name = name // without the random part an upload gets, so a body's address for it stays right
      }
      put('media', id, values)
    }
  } finally {
    files.close()
  }
  for (const { id, by, ...values } of posts) put('posts', id, { comments_closed: false, ...values, author: (by && people[by]) ?? '' })
  for (const { id, ...values } of pages) put('pages', id, values)
  put('site', 'pocketpresssite', site)
}
