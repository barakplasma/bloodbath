/// <reference path="../../types.d.ts" />

/** Whether the roles extension is on. `roles: {enabled: false}` in pocketone.yaml turns it off, and $roles is gone. */
export const hasRoles = (): boolean => typeof $roles !== 'undefined'

/** Whether the scopes extension is on: `scopes: {enabled: false}` turns it off, and $scopes is gone. */
export const hasScopes = (): boolean => typeof $scopes !== 'undefined'

/** Whether an account has a scope. Superusers have them all, and without the scopes extension nobody else has any. */
export const can = (auth: core.Record | null | undefined, scope: string): boolean =>
  hasScopes() ? $scopes.can(auth, scope) : !!auth?.isSuperuser()

/** What an account may do, for the buttons and messages of both dashboards. */
export function person(auth: core.Record) {
  const all = can(auth, 'posts:all')
  return {
    id: auth.id, staff: auth.collection().name === 'staff',
    all, // everyone's posts, not only their own
    writes: all || can(auth, 'posts:own'), publishes: can(auth, 'posts:publish'), pages: can(auth, 'pages'),
  }
}
