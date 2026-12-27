// The home page's cards: the posts to review and the newest ones, or for who writes only their own posts, their drafts.
import { count, date } from 'api'
import { button, link, muted } from 'ui'
import { person, stateBadge } from './press'

const write = (primary: boolean) => button({ label: 'Write a post', icon: 'pen-line', primary, href: '/_/posts/new' })
const rows = (posts: any[], about: (p: any) => any) => (
  <ul class="rows">{posts.map((p) => <li><span>{link(p.title, '/_/posts/' + p.id)}</span><span>{about(p)}</span></li>)}</ul>
)

export default function home(ctx: pages.Context): superdash.HomeCard[] {
  const pb = ctx.pb(), me = person(ctx), posts = pb.collection('posts')
  const fields = 'id,title,status,published_at,updated,author,expand.author.name'
  if (!me.all) {
    const mine = posts.getList(1, 5, { filter: pb.filter('author = {:id} && status != "published"', { id: me.id }), sort: '-updated', fields })
    return [{
      title: 'Your drafts', path: '', order: 1,
      content: <>
        {mine.items.length ? rows(mine.items, stateBadge) : <p>{muted("You have no drafts. What you write is here until it's published.")}</p>}
        <p>{write(true)}</p>
      </>,
    }]
  }
  const recent = posts.getList(1, 5, { sort: '-updated', fields, skipTotal: true })
  const card = {
    title: 'Recent posts', path: '', order: 1,
    content: <>
      {recent.items.length ? rows(recent.items, (p) => (p.status === 'published' ? date(p.updated).slice(0, 10) : stateBadge(p))) : <p>{muted('No posts yet.')}</p>}
      <p>{write(false)}</p>
    </>,
  }
  if (!me.publishes) return [card]
  // reviewing ends in publishing, so it's to do for who can
  const waiting = posts.getList(1, 5, { filter: 'status = "review"', sort: 'updated', expand: 'author', fields })
  const todo = waiting.items.map((p: any) => ({
    title: `Review "${p.title}"`, path: p.id, todo: true, order: 1,
    content: p.expand?.author ? 'By ' + p.expand.author.name : 'Waiting to be published',
  }))
  const rest = waiting.totalItems - waiting.items.length
  if (rest > 0) todo.push({ title: `${count(rest, 'more post')} to review`, path: '?status=review', todo: true, order: 1, content: '' })
  return [...todo, card]
}
