// Adds a person: an account with its roles.
import { refused } from 'api'
import { check, nameOf, several, typed } from '../_private/roles'
import { choices, collection, listOf, named, parents } from '../_private/people'

export default {
  load(ctx) {
    const c = collection(ctx, ctx.req.query('collection') || ''), { min } = c.fields.find((f: any) => f.name === 'password')
    ctx.meta('title', 'Add person')
    return {
      parents: parents(c.name), c, byName: named(c), min, ...choices(ctx), problem: '', more: [], errors: {},
      confirms: /\bverified\b/.test(c.authRule ?? ''), // only accounts with a confirmed email can sign in
      values: { email: '', name: '', roles: [] as string[], verified: true },
    }
  },
  post(ctx) {
    const { c, byName, confirms, roles, min } = ctx.data
    const values = { email: typed(ctx, 'email'), name: typed(ctx, 'name'), roles: several(ctx, 'roles').filter((id) => roles.some((r: any) => r.id === id)), verified: typed(ctx, 'verified') === 'on' }
    const password = ctx.req.event.request!.postFormValue('password')
    // the password is never sent back to the page
    const again = (errors: any, problem: string, more: string[] = []) => (ctx.res.status(400), { values, errors, more, problem: password && !errors.password ? problem + ' Type the password again too.' : problem })
    const errors: { [input: string]: string } = {}
    if (!values.email) errors.email = 'Type an email address.'
    if (!password) errors.password = 'Choose a password.'
    else if ([...password].length < min) errors.password = `Use at least ${min} characters.`
    if (values.email && ctx.pb().collection(c.name).getList(1, 1, { filter: ctx.pb().filter('email:lower = {:email}', { email: values.email.toLowerCase() }) }).totalItems) errors.email = `Someone in ${c.name} has this email already.`
    if (Object.keys(errors).length) return again(errors, check)
    try {
      ctx.pb().collection(c.name).create({ email: values.email, password, passwordConfirm: password, roles: values.roles, ...(byName ? { name: values.name } : {}), ...(confirms ? { verified: values.verified } : {}) })
    } catch (e) {
      const { problem, errors } = refused(e)
      const others = Object.keys(errors).filter((k) => !['email', 'name', 'password', 'roles'].includes(k))
      return again(errors, Object.keys(errors).length ? check : problem, others.map((k) => `${k}: ${errors[k]}`))
    }
    return ctx.res.redirect(listOf(c.name), { status: 303, flash: `Added ${values.email}${values.roles.length ? ' as ' + roles.filter((r: any) => values.roles.includes(r.id)).map(nameOf).join(', ') : ''}.` })
  },
} satisfies pages.Handlers
