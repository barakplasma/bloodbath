/// <reference path="../types.d.ts" />

// Comments: the accounts of the people who read (users), what they write (comments), and what each may still do
// (comment_limits, comment_blocks). The staff who moderate have the scope `comments` (the first migration). What a rule can't say is
// in pb_hooks/comments.pb.ts.
migrate(
  (app) => {
    const mail = (say, button, address, end) =>
      `<p>Hello,</p>\n<p>${say}</p>\n<p>\n  <a class="btn" href="{APP_URL}${address}?token={TOKEN}" target="_blank" rel="noopener">${button}</a>\n</p>\n<p><i>${end}</i></p>`

    // The readers. Nothing about them is public: the site shows the name they chose, and nothing else. They change their
    // account on the site's pages (pb_pages/account), so the API only shows them their own.
    const users = app.findCollectionByNameOrId('users')
    users.createRule = '@request.context = "oauth2"' // a first sign-in with GitHub or Google, if you set one up
    users.updateRule = null
    users.deleteRule = null
    users.authAlert.enabled = false
    users.addIndex('idx_email__pb_users_auth_', true, 'email COLLATE NOCASE', "`email` != ''") // Ada@ and ada@ are one account
    users.oauth2.mappedFields.avatarURL = ''
    users.fields.add(new BoolField({ name: 'blocked', hidden: true })) // may not comment
    users.fields.add(new BoolField({ name: 'pending', hidden: true })) // asked for on the site, and not confirmed yet
    users.fields.add(new BoolField({ name: 'passwordless', hidden: true })) // signed up with GitHub or the like, and set no password yet
    users.verificationTemplate.subject = 'Confirm your email address for {APP_NAME}'
    users.verificationTemplate.body = mail(
      'Someone, most likely you, asked for an account at {APP_NAME} with this address. Choose a password to finish.', 'Finish your account',
      '/account/confirm', "If it wasn't you, ignore this email. There is no account until someone uses the link.",
    )
    users.resetPasswordTemplate.subject = 'Your password at {APP_NAME}'
    users.resetPasswordTemplate.body = mail(
      'Someone, most likely you, asked for a new password or a new account at {APP_NAME}. You have an account already. To set a new password, use this link.',
      'Set a new password', '/account/reset', "If it wasn't you, ignore this email. Your password stays as it is.",
    )
    app.save(users)

    const posts = app.findCollectionByNameOrId('posts')
    posts.fields.add(new BoolField({ name: 'comments_closed' }))
    app.save(posts)

    const site = app.findCollectionByNameOrId('site')
    site.fields.add(new BoolField({ name: 'comments' }))
    app.save(site)
    const settings = app.findRecordById('site', 'pocketpresssite')
    settings.set('comments', true)
    app.save(settings)

    const staff = app.findCollectionByNameOrId('staff')
    const may = (...scopes) =>
      `(@request.auth.collectionName = "staff" && (${scopes.map((p) => `@request.auth.scopes ?= "${p}"`).join(' || ')}))`
    const moderator = may('comments')
    const mine = '(@request.auth.collectionName = "users" && reader = @request.auth.id) || (@request.auth.collectionName = "staff" && staff = @request.auth.id)'
    app.save(
      new Collection({
        type: 'base',
        name: 'comments',
        // Visitors read comments on the site's pages, which show a name with each. The API has no public list.
        listRule: `${moderator} || ${mine}`,
        viewRule: `${moderator} || ${mine}`,
        createRule: `(@request.auth.collectionName = "users" && @request.auth.verified = true) || ${may('posts:own', 'posts:all', 'pages', 'comments')}`,
        updateRule: moderator,
        deleteRule: `${moderator} || ${mine}`,
        fields: [
          { type: 'relation', name: 'post', required: true, collectionId: posts.id, maxSelect: 1, cascadeDelete: true },
          // who wrote it: a reader, or someone on the staff
          { type: 'relation', name: 'reader', collectionId: users.id, maxSelect: 1, cascadeDelete: true },
          { type: 'relation', name: 'staff', collectionId: staff.id, maxSelect: 1 },
          { type: 'text', name: 'body', required: true, max: 2000, presentable: true }, // plain text
          { type: 'select', name: 'state', required: true, maxSelect: 1, values: ['waiting', 'shown', 'hidden'] },
          { type: 'autodate', name: 'created', onCreate: true },
          { type: 'autodate', name: 'updated', onCreate: true, onUpdate: true },
        ],
        indexes: [
          'CREATE INDEX `idx_comments_post` ON `comments` (`post`, `state`, `created`)',
          'CREATE INDEX `idx_comments_reader` ON `comments` (`reader`, `state`)',
          'CREATE INDEX `idx_comments_state` ON `comments` (`state`, `created`)',
        ],
      }),
    )

    // How often something was done, by whom: pb_hooks/pocketpress/comments-limits.ts. The keys are hashes, so no address is
    // in here. No rules: only code in the app reads it.
    app.save(
      new Collection({
        type: 'base',
        name: 'comment_limits',
        fields: [
          { type: 'text', name: 'key', required: true, max: 64 },
          { type: 'number', name: 'count', onlyInt: true },
          { type: 'number', name: 'ends', onlyInt: true }, // unix seconds
        ],
        indexes: ['CREATE UNIQUE INDEX `idx_comment_limits_key` ON `comment_limits` (`key`)'],
      }),
    )

    // Blocked readers who deleted their account: a hash of the address, so a new account for it is blocked too. The
    // dashboard lists them without it, under Blocked readers.
    app.save(
      new Collection({
        type: 'base',
        name: 'comment_blocks',
        fields: [
          { type: 'text', name: 'key', required: true, hidden: true, max: 64 },
          { type: 'autodate', name: 'created', onCreate: true },
        ],
        indexes: ['CREATE INDEX `idx_comment_blocks_key` ON `comment_blocks` (`key`)'],
      }),
    )
  },
  (app) => {
    for (const name of ['comment_blocks', 'comment_limits', 'comments']) app.delete(app.findCollectionByNameOrId(name))
    for (const [name, fields] of [['posts', ['comments_closed']], ['site', ['comments']], ['users', ['blocked', 'pending', 'passwordless']]]) {
      const collection = app.findCollectionByNameOrId(name)
      for (const field of fields) collection.fields.removeByName(field)
      if (name === 'users') {
        collection.createRule = ''
        collection.addIndex('idx_email__pb_users_auth_', true, '`email`', "`email` != ''")
        collection.updateRule = collection.deleteRule = 'id = @request.auth.id'
      }
      app.save(collection)
    }
  },
)
