// A file as plain text: a log's end, or the start of anything else.
import { above, ask, param, type Text } from './_private/files'

const part = 256 * 1024

export const load = (ctx: pages.Context) => {
  const path = param(ctx, 'path'), log = path.startsWith('logs/')
  const from = Number(param(ctx, 'from') || (log ? -part : 0))
  ctx.meta('title', path.split('/').at(-1))
  // no file: it isn't text
  return { parents: above(path), path, log, file: ask<Text>(ctx, '/text', { query: { path, offset: from, limit: part } }, 415) }
}
