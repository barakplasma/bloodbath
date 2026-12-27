---
title: Roles
description: Make roles such as Author and Editor in the dashboard, give them to people, and check what they allow in pages, API rules and hooks.
path: /docs/superdash/roles
section: For end-user admins
discussion: "pocketone.dev/docs/features/roles"
---

# Roles

Your app's code declares scopes. Each one is something people can do, such as write new posts or edit anyone's. In the dashboard you
put scopes together into roles, and give each person the roles they need. This page shows it in
[Superdash](../../superdash/docs/index.md). The [classic dashboard has it too](#in-the-classic-dashboard).

![Settings, Access, Roles in Superdash: Author and Editor, what each may do, and how many people have each](roles.webp)

## 1. Declare the scopes

List them in the `+superdash.ts` of [your page's folder](/docs/superdash/your-pages): a name for your code, and what it lets
someone do.

```ts
// pb_pages/_superdash/blog/+superdash.ts
export default {
  menu: [{ heading: 'Blog', icon: 'pencil', tabs: [{ label: 'Posts' }] }],
  scopes: {
    'blog:create': 'Write new posts',
    'blog:edit_own': 'Edit their own posts',
    'blog:edit_any': 'Edit anyone’s posts',
    'blog:publish': 'Publish posts',
  },
} satisfies superdash.Options
```

They're in the dashboard as soon as you save the file. People with any of them can open the folder's pages, and nobody else
but superusers.

Scopes don't have to belong to a page. An app that only checks them in API rules and hooks declares them in a hook file:

```js
// pb_hooks/scopes.pb.js
$scopes.declare({
  'blog:create': 'Write new posts',
  'blog:publish': 'Publish posts',
}, { group: 'Blog' })
```

A page can then name the ones that open it: `scopes: ['blog:create']`. Declare each scope in one place. Declaring it twice is an
error, which says where both are.

## 2. Make a role

Open **Settings > Access > Roles** as a superuser and click **Add role**. Name it, and tick what it allows. Click a role to
change it later, which applies at once to everyone who has it.

![Editing the Author role: its name, its description, and a box for each of the blog's four scopes, with two ticked](role.webp)

Deleting a role takes it away from the people who have it. Their accounts stay.

## 3. Choose who can have roles

Roles go to the accounts in your auth collections, as many of them as you like. Open **Settings > Access > People**, then
**Collections with roles** in the **…** menu, and click **Turn on roles** beside each one. The first time, the page has a
**Choose a collection** button instead.

![Collections with roles: partners with a Turn on roles button, and staff, which is on](collections.webp)

These accounts also need to be able to [sign in to the dashboard](/docs/superdash/your-users).

## 4. Give people roles

**People** lists the accounts, with a tab for each collection when there are several:

![People, with the tabs partners and staff, and the roles of four people in staff: Ada is Author and Editor, Margaret has no role](people.webp)

Click a person, tick their roles and save. Someone with several may do what any of them allows.

![Choosing roles for grace@example.com: Author and Editor, with Author ticked](person.webp)

**Add person** makes a new account and gives it roles in one step.

Only superusers can give out roles, or see who has which. An account can't change its own, whatever the collection's API
rules say.

## 5. Check scopes

Opening the page doesn't protect what's on it. Check the scope wherever it matters, never the role, so that a superuser
can change what a role allows without touching your code. In a page:

```ts
if (!$scopes.can(ctx.auth, 'blog:publish')) throw ctx.httpError(403)
```

In a hook:

```js
if (!$scopes.can(e.auth, 'blog:publish')) throw new ForbiddenError()
```

In a collection's API rules, such as who may update a post:

```
@request.auth.scopes ?= "blog:edit_any" ||
(author = @request.auth.id && @request.auth.scopes ?= "blog:edit_own")
```

Write it with `?=`. With `=`, every scope the person holds would have to be that one
([reference](/docs/extensions/scopes#check-scopes)).

Superusers hold every scope.

## In the classic dashboard

**Settings > Extensions > Roles** has the same roles and people, on two tabs. **Collections with roles** is on the **People** tab.

![The classic dashboard's Settings, Extensions, Roles: Author and Editor, what each may do, and how many people have each](classic-roles.webp)

People can sign in to either dashboard. In the classic one they get
[the collections that the API rules let them list](/docs/superdash/your-users#in-the-classic-dashboard).

## Limit a token or a connected app

An [API token](/docs/tokens) acts as a person. To let a script write posts and nothing else, choose **Write new posts** when you
make the token. When someone [connects an app or an AI agent](/docs/oauth), they can choose from the scopes they hold.

A token does only what both its owner's roles and its own list allow. If the owner loses a role, the token loses it too.

In your code there's nothing to add: the same `$scopes.can` and the same API
rules check the person and the token.

## Start an app with roles

Roles and who has them are data, like records. For a new copy of your app to start with some, add them in a migration, with
the scopes by name:

```js
// pb_migrations/1700000000_roles.js
migrate((app) => {
  $roles.define({
    roles: [
      { name: 'author', label: 'Author', scopes: ['blog:create', 'blog:edit_own'] },
    ],
    collections: ['staff'],
  })
})
```

It adds what's missing and never overwrites what a superuser changed.

## Scopes of extensions

Some extensions add scopes of their own to the list. With [Billing](/docs/extensions/billing), a role can let someone refund
payments or manage anyone's subscription.

## Scopes that everyone holds

A scope can be for every account of a collection, without a role. Say so where you declare it:

```js
$scopes.declare({ 'blog:comment': { label: 'Comment on posts', for: ['users'] } }, { group: 'Blog' })
```

**Settings > Access > Scopes** lists these, together with what extensions give every account, such as seeing their own subscription. A
superuser can switch each one off there, and add others.
