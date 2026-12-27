// The editor for PocketBase's own dashboard (pb_hooks/pocketpress/classic/main.js), which has no pages of its own on the
// server: pictures are records there, read and saved with the signed-in account's token.
import { source } from './upload.js'

export { mount } from './mount.js'
export { cover } from './pictures.js'
export { upload } from './upload.js'
export { excerptOf, imageAddress } from '../../pb_hooks/pocketpress/document.ts'

const media = () => app.pb.collection('media')

/** A record of media, as the pickers show it. */
export function picture({ id, file, alt, uploaded_by }) {
  const src = `/api/files/media/${id}/${file}`
  return { id, src, thumb: src + '?thumb=320x240', alt, by: uploaded_by }
}

/** What the API said, as an Error with words to show. */
const said = (err) => new Error(Object.values(err.response?.data ?? {})[0]?.message || err.message || "That didn't work. Try again.")

Object.assign(source, {
  async upload(data) {
    const who = app.pb.authStore.record
    if (who.collectionName === 'staff') data.set('uploaded_by', who.id)
    try {
      return picture(await media().create(data, { requestKey: null }))
    } catch (err) {
      throw said(err)
    }
  },
  async list(page) {
    try {
      const { items, totalPages } = await media().getList(page, 40, { sort: '-created,-id', requestKey: null })
      return { items: items.map(picture), last: totalPages }
    } catch (err) {
      throw said(err)
    }
  },
  latest: () => app.pb.collection('posts').getList(1, 12, { filter: 'status = "published" && published_at <= @now', sort: '-published_at', fields: 'title,excerpt,cover', skipTotal: true, requestKey: null }),
})
