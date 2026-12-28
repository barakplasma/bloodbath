// Sending pictures to Media. One that's larger than Media takes is made smaller first.

/** Where pictures and posts come from: these pages of Superdash, unless classic.js says otherwise. */
export const source = {
  upload: (data) => ask('/_/media/upload', { method: 'POST', body: data }), // { id, src, alt }
  list: (page) => ask('/_/media/list?page=' + page), // { items: [{ id, src, thumb, alt }], last }
  latest: () => ask('/_/media/latest'), // { items: [{ title, excerpt, cover }] }
}

const types = ['image/jpeg', 'image/png', 'image/webp', 'image/gif']
const maxBytes = 4 * 1024 * 1024 // as the media collection has it
const maxSide = 2560

async function smaller(file) {
  if (file.type === 'image/gif') return file // it may move
  let picture
  try {
    picture = await createImageBitmap(file)
  } catch {
    if (types.includes(file.type)) return file
    throw new Error(`"${file.name}" isn't a picture this browser can read. Use JPEG, PNG, WebP or GIF.`)
  }
  const side = Math.max(picture.width, picture.height)
  if (types.includes(file.type) && file.size <= maxBytes && side <= maxSide) return file
  const canvas = document.createElement('canvas')
  const type = file.type === 'image/jpeg' ? 'image/jpeg' : 'image/webp'
  for (const [most, quality] of [[maxSide, 0.88], [maxSide, 0.75], [1600, 0.75]]) {
    const scale = Math.min(1, most / side)
    canvas.width = Math.round(picture.width * scale)
    canvas.height = Math.round(picture.height * scale)
    canvas.getContext('2d').drawImage(picture, 0, 0, canvas.width, canvas.height)
    const made = await new Promise((done) => canvas.toBlob(done, type, quality))
    // a browser that can't write WebP gives a PNG
    if (made && made.size <= maxBytes) return new File([made], file.name.replace(/\.\w+$/, '') + '.' + made.type.split('/')[1].replace('jpeg', 'jpg'), { type: made.type })
  }
  return file
}

/** Uploads a picture: { id, src, alt }. What it throws can be shown. */
export async function upload(file, alt = '') {
  if (!file.type.startsWith('image/')) throw new Error(`"${file.name}" isn't a picture. Use JPEG, PNG, WebP or GIF.`)
  const sent = await smaller(file)
  if (sent.size > maxBytes) throw new Error(`"${file.name}" is larger than 4 MB.`)
  const data = new FormData()
  data.set('file', sent, sent.name || 'picture')
  data.set('alt', alt)
  return source.upload(data)
}

/** An answer of those pages, or an Error with what to say. */
async function ask(url, options) {
  let res
  try {
    res = await fetch(url, options)
  } catch {
    throw new Error("The app didn't answer. Try again.")
  }
  const answer = await res.json().catch(() => undefined)
  if (res.status === 401) throw new Error('You are signed out. Sign in in another tab, then try again here.')
  if (!res.ok || !answer) throw new Error(answer?.message || "That didn't work. Try again.")
  return answer
}
