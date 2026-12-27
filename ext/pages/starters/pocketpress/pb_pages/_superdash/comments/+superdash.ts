// The comments, for who may moderate them. It's a tab of Posts.
import { count } from 'api'
import { mail } from './_private/moderate'
const { commentsOn } = require(__hooks + '/pocketpress/comments')

export default {
  menu: [{ heading: 'Posts', order: 20, tabs: [{ label: 'Comments' }] }],
  scopes: ['comments'],
  home(ctx) {
    if (!commentsOn(ctx.app)) return
    const waiting = ctx.pb().collection('comments').getList(1, 1, { filter: 'state = "waiting"', fields: 'id' }).totalItems
    const todo: superdash.HomeCard[] = []
    if (waiting) todo.push({ title: `${count(waiting, 'comment')} to approve`, path: '', todo: true, order: 2, content: "From readers who haven't had one approved before" })
    const problem = mail(ctx)
    if (problem) todo.push({ title: problem.title, path: '', todo: true, order: 90, content: problem.text })
    return todo
  },
} satisfies superdash.Options
