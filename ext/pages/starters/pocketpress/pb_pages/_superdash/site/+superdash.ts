// The site's menu and settings, which are tabs of Pages.
const { can } = require(__hooks + '/pocketpress/can')

export default {
  menu: [{ heading: 'Pages', order: 21, tabs: [{ label: 'Menu', path: 'menu' }, { label: 'Site' }] }],
  allow: (ctx) => can(ctx.auth, 'pages'),
} satisfies superdash.Options
