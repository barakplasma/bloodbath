---
title: "Scopes and roles in PocketOne"
description: Your code says what people can do in your app, and you decide in the dashboard who gets to do it. API tokens use the same list.
date: 2026-12-27T21:33:54-08:00
author: Ben Allfree
tags: Roles, Scopes
image: /blog/img/scopes-and-roles-social.png
---

I started out wanting roles for [Superdash](/blog/superdash), so that an author could write posts and an editor could publish them. Then I realized that API tokens already had something very similar. A token could be limited to a few scopes, and a scope is a name for one thing you can do.

So I joined them. In alpha.18, your code works with scopes, and a role is a set of scopes that you give to people.

## Declaring scopes

You list your app's scopes in a hooks file, each with a few words for whoever hands out the roles:

```js
// pb_hooks/scopes.pb.js
$scopes.declare({
  'posts:write': 'Write posts, and edit their own',
  'posts:edit_all': 'Edit anyone’s posts',
  'posts:publish': 'Publish posts',
}, { group: 'Blog' })
```

Nobody has a new scope until you give it to them, apart from superusers, who have all of them. If you declare the same name twice, you get an error that says where.

## Checking scopes

In an API rule, you check `@request.auth.scopes`. This one lets people edit their own posts, or anyone's if they have the scope for it:

```
@request.auth.scopes ?= "posts:edit_all" ||
(author = @request.auth.id && @request.auth.scopes ?= "posts:write")
```

Use `?=` there and not `=`, because an account usually has several scopes.

In a hook, you ask `$scopes.can`:

```js
onRecordUpdateRequest((e) => {
  const published = e.record.get('status') === 'published'
  if (published && !$scopes.can(e.auth, 'posts:publish')) {
    throw new ForbiddenError('You can’t publish posts.')
  }
  e.next()
}, 'posts')
```

A route can require one:

```js
routerAdd('POST', '/api/newsletter', (e) => {
  // ...
}, $scopes.require('posts:publish'))
```

## Making roles

You make roles in the dashboard and tick what each one can do. This is Editor:

![Editing the Editor role in Superdash, with a box ticked for each of the blog's three scopes](/blog/img/scopes-editor-role.webp)

Then you give people one role or several. The same screens are in PocketBase's dashboard, under **Settings > Extensions > Roles**.

Your code never asks what role someone has. If you want authors to publish their own posts, you tick **Publish posts** for Author and save, and it works from their next request.

A migration can add the roles that a new copy of your app starts with:

```js
migrate((app) => {
  $roles.define({
    roles: [
      { name: 'author', label: 'Author', scopes: ['posts:write'] },
      {
        name: 'editor',
        label: 'Editor',
        scopes: ['posts:write', 'posts:edit_all', 'posts:publish'],
      },
    ],
    collections: ['staff'],
  })
})
```

## Scopes without a role

Some scopes are for everybody. You can give one to every account in a collection where you declare it:

```js
$scopes.declare({
  'posts:comment': { label: 'Comment on posts', for: ['users'] },
})
```

**Settings > Access > Scopes** in Superdash lists these, along with the ones that extensions give out, such as people managing their own subscription if you use Billing. You can turn each one off there and add your own.

## Tokens

An API token belongs to a person, and you can limit it to some of their scopes. A request with that token can only do what both the person and the token are allowed to do. If Ed is an editor and makes a token with only `posts:write`, the token can edit Ed's own posts and nobody else's.

That works for connected apps and AI agents too, and there's nothing to add to your code for it.

## If you used Access or token scopes

The Access extension is now called Scopes. Rename its section in `pocketone.yaml` from `access` to `scopes`, because the app won't start with the old name. What you set up in the dashboard is kept.

`$apiTokens` is gone, and `$scopes` does its job. If you had this:

```js
$apiTokens.registerScope({ name: 'notes:write', description: 'Change notes', paths })
$apiTokens.requireScope('notes:write')
$apiTokens.hasScope(e, 'notes:write')
```

It's this now:

```js
$scopes.declare({
  'notes:write': { label: 'Change notes', for: ['*'], paths },
})
$scopes.require('notes:write')
$scopes.can(e.auth, 'notes:write')
```

Keep `for: ['*']` if every account should be able to use the scope, as before. Without it, you give the scope out with roles.

In API rules, `@request.headers.x_token_scope_notes_write = "1"` becomes `@request.auth.scopes ?= "notes:write"`. Change your rules as part of the upgrade, because one that still reads the old header lets nobody in.

The [API tokens changelog](https://github.com/pocketonehq/pocketone/blob/main/ext/api-tokens/CHANGELOG.md) has the rest, including the names for Go builds. The [Roles](/docs/superdash/roles) and [Scopes](/docs/extensions/scopes) docs cover everything else.
