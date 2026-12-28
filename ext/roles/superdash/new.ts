// Adds a role.
import { again, form, no, read, slug } from './_private/form'
import { crumbs, home, store } from './_private/roles'

export default {
  load(ctx) {
    ctx.meta('title', 'Add role')
    return { parents: crumbs, ...form(ctx) }
  },
  post(ctx) {
    const { values, errors } = read(ctx), name = values.name || slug(values.label)
    const at = values.name ? 'name' : 'label' // where the person can change it
    if (!errors.label && !/^[a-z][a-z0-9_-]*$/.test(name)) errors.name = values.name ? 'Use lowercase letters, numbers and dashes, starting with a letter, such as shop-manager.' : 'Type a code name with the letters a to z, such as editor.'
    if (!Object.keys(errors).length && store(ctx).getList(1, 1, { filter: ctx.pb().filter('name = {:name}', { name }) }).totalItems) errors[at] = `There's a role called ${name} already. Choose another name.`
    if (Object.keys(errors).length) return again(ctx, values, { errors })
    try {
      store(ctx).create({ ...values, name })
    } catch (e) {
      return no(ctx, values, e)
    }
    return ctx.res.redirect(home, { status: 303, flash: `Added the role ${values.label}.` })
  },
} satisfies pages.Handlers
