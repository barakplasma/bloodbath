// ---- ext/scopes: $scopes ----

/** The types of $scopes. */
declare namespace scopes {
  /** What `$scopes.declare` takes for one scope. */
  interface Options {
    /** Its name for people, such as `Publish posts`. */
    label: string;
    /** What it lets someone do, when the label doesn't say enough. */
    description?: string;
    /**
     * The auth collections whose accounts all hold it: `['users']`, or `['*']` for every one. Without it, an account holds the
     * scope when a role or a row of Settings > Extensions > Scopes gives it. A superuser can switch these off there.
     */
    for?: string[];
    /**
     * URL prefixes where a token limited to the scope works, such as `/api/notes/`. It also works on a records API request
     * whose API rule asks for the scope, so a scope for collections needs none.
     */
    paths?: string[];
    /** Only these HTTP methods of `paths` (GET covers HEAD). */
    methods?: string[];
    /** The only auth collections whose accounts can hold it. */
    collections?: string[];
    /** Lets a token hold it for some values only (`notes=abc123`): what a value is, such as `a note id`. */
    values?: string;
  }
  /** A scope, as `$scopes.list` gives it. */
  interface Scope {
    name: string;
    label: string;
    description: string;
    /** The heading it's listed under. */
    group: string;
    /** The extension that declared it, `''` for the app's own and for a contract's that no extension declared. */
    extension: string;
    for: string[];
    paths: string[];
    methods: string[];
    collections: string[];
    values: string | null;
    /** Whether a superuser can give it to accounts, such as in a role. */
    assignable: boolean;
  }
}

/**
 * What the app's accounts may do (ext/scopes, the scopes/v1 contract). A scope is one thing your code can do, such as
 * `posts:publish`. Your code declares it and checks it. Superusers can do everything. Anyone else does what a role or
 * Settings > Extensions > Scopes gives them, and a token or a connected app can be limited to part of that.
 *
 * In an API rule: `@request.auth.scopes ?= "posts:publish"`.
 *
 * @group PocketOne
 */
declare var $scopes: {
  /**
   * Says which scopes your code checks: a name, and what it lets someone do. Call it each time the app starts, at the top
   * level of a `pb_hooks` file or in `+config.ts`. A migration runs only once. A name that is already declared is an error.
   *
   * Names have lower-case letters, digits, `:` and `_`. Whoever holds `posts` also holds `posts:read`.
   * @example
   * $scopes.declare({
   *   "posts:write": "Write posts",
   *   "posts:publish": { label: "Publish posts", description: "Their own and everyone else's." },
   *   "posts:comment": { label: "Comment on posts", for: ["users"] },
   * }, { group: "Blog" })
   */
  declare(
    scopes: { [name: string]: string | scopes.Options },
    options?: { /** The heading they're listed under. */ group?: string },
  ): void;
  /**
   * Whether the account may do what the scope names, within what its token is limited to. True for a superuser, false for
   * null. With a value, it's about that one. Without, it's about every value.
   * @example
   * if (!$scopes.can(e.auth, "posts:publish")) throw new ForbiddenError()
   * @go scopesv1.Scopes
   */
  can(auth: core.Record | null | undefined, scope: string, value?: string): boolean;
  /** Which values of a scope the account may act on: every one, or those its token is limited to. */
  values(auth: core.Record | null | undefined, scope: string): { all: boolean; values: string[] };
  /**
   * A middleware that lets only accounts with the scope through. For a scope with values, some of them are enough: check
   * the one the request is about with `can`.
   * @example
   * routerAdd("POST", "/api/notes/archive", (e) => { ... }, $scopes.require("notes:write"))
   */
  require(scope: string): any;
  /** Every scope the app, its extensions and their contracts have, by name. The contracts' are known once the app serves. */
  list(): scopes.Scope[];
};
