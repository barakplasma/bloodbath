// Media: the site's pictures. It's a tab of Posts, or of Pages for an account that has no posts.
import { person } from '../posts/_private/press'
const { can } = require(__hooks + '/pocketpress/can')

export default {
  menu: (ctx) => [{ heading: person(ctx).writes ? 'Posts' : 'Pages', order: 30, tabs: [{ label: 'Media' }] }],
  allow: (ctx) => ['posts:own', 'posts:all', 'pages'].some((p) => can(ctx.auth, p)),
} satisfies superdash.Options
