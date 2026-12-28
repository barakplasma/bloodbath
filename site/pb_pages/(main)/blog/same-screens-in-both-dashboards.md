---
title: "An experiment: the same screens in both dashboards"
description: Extensions and apps can put their screens in PocketBase's dashboard and in Superdash. I want to find out which one people like more.
date: 2026-12-27T21:33:54-08:00
author: Ben Allfree
tags: Superdash, Extensions
image: /blog/img/same-screens-in-both-dashboards-social.png
---

PocketOne alpha.18 comes with two dashboards. PocketBase's is the one that opens, as before, and [Superdash](/blog/superdash) is one click away.

Some people were worried that Superdash would replace PocketBase's dashboard. I'd rather let you decide which one you like more, so for now I'm trying something. The extensions have their screens in both, and your own app's screens can be in both too.

This is Edie, who is an editor on a [PocketPress](/docs/starters/pocketpress) blog, looking at the posts in PocketBase's dashboard:

![PocketBase's dashboard signed in as Edie, an editor: Posts, Comments and Media at the side, and a list of posts with their status](/blog/img/both-dashboards-classic-posts.webp)

And this is the same list in Superdash:

![Superdash signed in as Edie: the same posts, with Posts, Comments and Media as tabs](/blog/img/both-dashboards-superdash-posts.webp)

## Settings for extensions

Most extensions have a few settings, and a settings page is usually a form. An extension describes its form once, in Go. This is the one for API URL, with a shorter help text:

```go
Fields: []settingsv1.Field{
	{
		Key:   "apiUrl",
		Label: "API URL",
		Type:  settingsv1.FieldURL,
		Help:  "Leave it empty when the Application URL works.",
	},
},
```

Each dashboard draws the form from that list in its own style, and they save to the same place.

![The API URL form in PocketBase's dashboard, under Settings, Extensions](/blog/img/both-dashboards-classic-settings.webp)

![The API URL form in Superdash's settings](/blog/img/both-dashboards-superdash-settings.webp)

## Pages of your own

A page of your own takes more work, because the two dashboards are built differently. Superdash renders a page on the server from a template. In PocketBase's dashboard, a page is a script that runs in the browser. So you write the page once for each.

They do share one file, which says what the menu item is called and which [scopes](/blog/scopes-and-roles) let someone open it:

```ts
// pb_pages/_superdash/posts/+superdash.ts
export default {
  menu: [
    { heading: 'Posts', icon: 'pen-line', tabs: [{ label: 'Posts' }] },
  ],
  scopes: ['posts:write', 'posts:edit_all'],
} satisfies superdash.Options
```

The Superdash page goes in the same folder. For PocketBase's dashboard, you add a folder with a script in a hook:

```js
// pb_hooks/posts.pb.js
$app.onServe().bindFunc((e) => {
  const fs = $os.dirFS(`${__hooks}/posts`)
  e.uiExtensions.push({ name: 'posts', fs })
  return e.next()
})
```

```js
// pb_hooks/posts/main.js
pocketone.screen('#/posts', async (route, here) => {
  const posts = await app.pb.collection('posts').getFullList()
  return t.div({ className: 'page' },
    here.sidebar(),
    t.div({ className: 'page-content' },
      t.ul({}, posts.map((p) => t.li({}, p.title)))))
})
```

`#/posts` is the same address the page has in Superdash, which is `/_/posts`. That's how PocketOne knows they belong together.

You don't have to write everything twice. PocketPress has a block editor for posts, and both dashboards use the same one. [Add your own pages](/docs/superdash/your-pages) goes through a whole example.

## Who sees what

Your app's own users can sign in to either dashboard, once you let their collection in. PocketBase's dashboard gets its menu for them from Superdash, so Edie has Posts in both and doesn't see Collections in either. Your API rules decide what Edie can read and change, in either one.

If you're a superuser, you get PocketBase's dashboard with everything it had before, and your app's items are next to PocketBase's own.

## Tell me which one you use

I don't know yet if writing a page twice is worth it. If you try both dashboards, tell me in the comments which one you ended up using and why.
