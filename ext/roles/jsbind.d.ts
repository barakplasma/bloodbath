// ---- ext/roles: $roles ----

/** The types of $roles. */
declare namespace roles {
  /** What an app starts with, for `$roles.define`. */
  interface Setup {
    /** Roles, each with the scopes it gives, by name. */
    roles?: { name: string; label?: string; description?: string; scopes?: string[] }[];
    /** The auth collections whose accounts can have roles. Each gets a hidden `roles` field. */
    collections?: string[];
  }
}

/**
 * Roles for the app's accounts (ext/roles, the roles/v1 contract). A role is a name for a set of scopes, which a superuser
 * chooses. An account holds the scopes of all its roles. Check scopes, with `$scopes.can`, never a role's name.
 *
 * Every call is local and sync. Inside a transaction (a migration, a `$app.runInTransaction` callback) a call is part of it.
 *
 * @group PocketOne
 */
declare var $roles: {
  /**
   * Adds the roles an app starts with, and turns roles on for its auth collections. What's there already stays
   * as it is, since a superuser may have changed it, so it's safe to run again. Everything is added or nothing is.
   *
   * A collection object loaded before the call doesn't have the new field: save it first, or load it again.
   * @example
   * migrate(() => {
   *   $roles.define({
   *     roles: [{ name: "editor", label: "Editor", scopes: ["posts"] }],
   *     collections: ["users"],
   *   })
   * })
   * @go rolesv1.Setup
   */
  define(setup: roles.Setup): void;
  /** Gives the account exactly these roles, by name, and saves it. `[]` takes them all away. */
  assign(account: core.Record, roles: string[]): void;
  /** The names of the account's roles, sorted, to show them. */
  names(account: core.Record | null | undefined): string[];
};
