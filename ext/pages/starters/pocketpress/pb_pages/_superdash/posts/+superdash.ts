// The posts. What each scope lets an account do is in the API rules (pb_migrations) and in pb_hooks/pocketpress.pb.ts:
// opening these pages gives nobody more than those do.
import home from './_private/home'

export default {
  menu: [{ heading: 'Posts', icon: 'pen-line', order: 10, tabs: [{ label: 'Posts' }] }],
  scopes: ['posts:own', 'posts:all'],
  home,
} satisfies superdash.Options
