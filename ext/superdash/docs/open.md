---
title: Open it and sign in
description: Switch from PocketBase's dashboard to Superdash, sign in, and let your app's own users sign in.
---

# Open it and sign in

## Switch to Superdash

### 1. Open the dashboard and click the link

Open `/_/`, where PocketBase's dashboard is. Click **Try the new Superdash!** under the sign-in form.

![PocketBase's superuser login, with the link Try the new Superdash! under the Login button](opt-in.webp)

### 2. Sign in

Superdash's own sign-in form opens, at `/_/login`. Use the same email and password.

![Superdash's sign-in form: email or username, password, and the link Use the classic superadmin](sign-in.webp)

### 3. You're in

`/_/` now opens Superdash for you, in every browser. Other superusers keep the dashboard they chose.

Links to PocketBase's dashboard, such as bookmarks and the ones in password reset emails, open the same thing in Superdash.
You can [switch back](switch-back.md) at any time.

![Superdash's home page: what needs doing, the last day's requests, the collections and the newest records](home.webp)

### If you're already signed in

**Try the new Superdash!** is also at the top of PocketBase's dashboard. Click it and Superdash opens, without signing in
again.

![PocketBase's dashboard showing the orders collection, with Try the new Superdash! in the bar at the top](opt-in-signed-in.webp)

## Ways to sign in

- **Every way your accounts sign in works here:** password, one-time password, OAuth2, and MFA in two steps.
- **For OAuth2**, register `{APP_URL}/api/oauth2-redirect` as the redirect URL with the provider.
- **Forgotten password** emails a link to set a new one.
- **You stay signed in** for as long as the collection's sign-in tokens last. Changing the password signs the account out.

## Let your users in

Superusers can always sign in. To let the accounts of another auth collection in, such as `staff`:

1. Open **Collections**, then **staff**, then its **Sign-in** tab.
2. Turn on **Superdash** and click **Save**.

![The staff collection's Sign-in tab, with the Superdash switch on at the bottom](let-in.webp)

They can sign in at `/_/login` right away. They don't see the superusers' pages, only the ones you open to them:
[Add your own pages](your-pages.md) shows how. Turning the switch off signs them out.

There's one form for everyone. Superdash tries the superusers first, then each collection in the order you let them in.

### From a migration

If a migration creates the collection, it can let its accounts in too, so a new copy of the app starts that way:

```js
app.save(staff)
$kv.set('_superdash/sign-in', [staff.id])
```

The value has the ids of all the collections that may sign in.
