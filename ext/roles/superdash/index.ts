// Every role, what it allows and how many people have it.
import { all, collections, holders, scopesFor } from './_private/roles'

export const load = (ctx: pages.Context) => {
  const cols = collections(ctx)
  return {
    cols,
    scopes: [...ctx.req.event.get('superdash').folders].some((f: string) => f.startsWith('scopes/')), // ext/scopes can be off
    roles: all(ctx).map((r) => ({ ...r, held: holders(ctx, cols, r.id), may: scopesFor(r.scopes ?? []).filter((s) => r.scopes?.includes(s.name)) })),
  }
}
