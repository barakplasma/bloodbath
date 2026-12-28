import { refused } from 'api'
import { crumb, find, home } from '../_private/media'
import { person } from '../../posts/_private/press'

export default {
  load(ctx) {
    const me = person(ctx), picture = find(ctx), pb = ctx.pb(), file = picture.src.split('/').pop()
    if (!picture.mine) throw ctx.httpError(404)
    ctx.meta('title', 'Delete picture')
    // The posts and pages this account can open. The file's name is in no other picture's address.
    const used = (name: string, where: string) =>
      pb.collection(name).getList(1, 20, { filter: pb.filter(where, { file }), fields: 'id,title', skipTotal: true }).items
        .map((r: any) => ({ title: r.title, href: (name === 'posts' ? me.writes : me.pages) && `/_/${name}/${r.id}`, kind: name === 'posts' ? 'Post' : 'Page' }))
    return {
      picture, used: [...used('posts', 'cover ~ {:file} || body ~ {:file}'), ...used('pages', 'body ~ {:file}')],
      // drafts this account can't open aren't in the list, so what's said about it leaves them out
      looked: `${me.all ? 'No post' : me.writes ? 'None of your posts, no published post' : 'No published post'} and no ${me.pages ? '' : 'published '}page uses this picture.`,
      parents: [crumb, { label: 'Picture', href: `${home}/${picture.id}` }],
    }
  },
  post(ctx) {
    try {
      ctx.pb().collection('media').delete(ctx.data.picture.id)
    } catch (e) {
      ctx.res.status(400)
      return refused(e)
    }
    return ctx.res.redirect(home, { status: 303, flash: 'Deleted.' })
  },
} satisfies pages.Handlers
