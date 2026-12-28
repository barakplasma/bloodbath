// A folder's list, from files/v1. Large ones come in parts.
import { ask, param, type List } from './_private/files'

export const load = (ctx: pages.Context) => {
  const after = param(ctx, 'after')
  return { list: ask<List>(ctx, '', { query: { path: param(ctx, 'path'), after, limit: 200 } }), after }
}
