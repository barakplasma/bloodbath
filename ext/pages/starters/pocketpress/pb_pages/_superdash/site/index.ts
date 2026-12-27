// The site's name, its look and its home page.
import { meanwhile, print } from 'api'
import { read, type Input } from 'inputs'
import { refusal, sent, site } from '../posts/_private/press'

const keys = ['name', 'tagline', 'footer', 'theme', 'home']
const fields: Input[] = keys.map((key) => ({ key, label: key, type: 'text' }))
fields.push({ key: 'comments', label: 'comments', type: 'bool' })

const load = (ctx: pages.Context) => {
  const s = site(ctx), values = Object.fromEntries([...keys, 'comments'].map((key) => [key, s[key]]))
  const published = ctx.pb().collection('pages').getFullList({ filter: 'status = "published"', sort: 'title', fields: 'id,title' })
  return { values, was: print(values), errors: {}, homes: [{ value: '', label: 'The blog' }, ...published.map((p: any) => ({ value: p.id, label: p.title }))] }
}

export default {
  load,
  post(ctx) {
    const { values, errors } = read(ctx, fields, ctx.data.values)
    const again = (more: any) => (ctx.res.status(400), { values, errors, ...more })
    if (!values.name) errors.name = 'Give the site a name.'
    if (!ctx.data.homes.some((h: any) => h.value === values.home)) {
      errors.home = 'That page is gone or a draft now. Choose another.'
      values.home = ''
    }
    if (Object.keys(errors).length) return again({ problem: "This wasn't saved. Check the fields below." })
    if (sent(ctx, 'was') !== ctx.data.was) return again({ problem: meanwhile })
    try {
      ctx.pb().collection('site').update('pocketpresssite', values)
    } catch (e) {
      return again(refusal(e, keys))
    }
    return ctx.res.redirect('/_/site/', { status: 303, flash: 'Saved.' })
  },
} satisfies pages.Handlers
