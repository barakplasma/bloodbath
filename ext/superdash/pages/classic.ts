// What PocketBase's dashboard shows an account, for its script (../stock/main.js): this dashboard's own menu, and the folders
// the account may open. ../switch.go asks for it, and gives what else it answers with. At its own address there's nothing.
import { folders, menu } from 'superdash'
import { drawing } from 'ui'

export default {
  get(ctx) {
    const { classic } = ctx.req.event.get('superdash')
    if (!classic) throw ctx.httpError(404)
    const items = menu(ctx).flatMap((s) => s.items).map(({ label, drawn, tabs }) => ({ label, icon: drawing(drawn), tabs: tabs.map(({ label, href }) => ({ label, href })) }))
    return ctx.res.json({ ...JSON.parse(classic), menu: items, folders: folders(ctx).map((f) => f.name) })
  },
} satisfies pages.Handlers
