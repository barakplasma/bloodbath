/// <reference path="../types.d.ts" />

// PocketPress's collections. Who may do what is here, in the API rules; pb_hooks/pocketpress.pb.ts checks what a rule
// can't say. The dashboard's screens (pb_pages/_superdash) save through the same API, so the same rules hold there.
migrate(
  (app) => {
    if (typeof $roles === 'undefined' || typeof $scopes === 'undefined') {
      throw new Error('PocketPress needs the roles and scopes extensions for its first start. Take `enabled: false` for them out of pocketone.yaml.')
    }
    // Someone on the staff with one of these scopes. Roles have them, and a superuser decides which.
    const may = (...scopes) =>
      `(@request.auth.collectionName = "staff" && (${scopes.map((p) => `@request.auth.scopes ?= "${p}"`).join(' || ')}))`
    const anyone = may('posts:own', 'posts:all', 'pages')
    const mine = (field) => `${field} = @request.auth.id`
    const images = ['image/jpeg', 'image/png', 'image/webp', 'image/gif']
    const dates = [
      { type: 'autodate', name: 'created', onCreate: true },
      { type: 'autodate', name: 'updated', onCreate: true, onUpdate: true },
    ]
    const slug = { type: 'text', name: 'slug', max: 120, pattern: '^[a-z0-9]+(-[a-z0-9]+)*$' }

    // The people who write. Only a superuser adds them and gives them roles.
    app.save(
      new Collection({
        type: 'auth',
        name: 'staff',
        createRule: null,
        updateRule: null,
        deleteRule: null,
        passwordAuth: { enabled: true, identityFields: ['email'] },
        authAlert: { enabled: false },
        fields: [
          { type: 'text', name: 'name', required: true, max: 80, presentable: true },
          ...dates,
        ],
      }),
    )

    // The roles a new site has. Change them in the dashboard's Settings, or make others there. The scopes
    // are declared in pb_hooks/pocketpress.pb.ts.
    $roles.define({
      roles: [
        { name: 'admin', label: 'Admin', description: 'Everything on the site.', scopes: ['posts:all', 'posts:publish', 'pages', 'comments'] },
        { name: 'editor', label: 'Editor', description: 'All posts, publishing included, and the comments.', scopes: ['posts:all', 'posts:publish', 'comments'] },
        { name: 'author', label: 'Author', description: 'Their own posts, which someone else publishes.', scopes: ['posts:own'] },
      ],
      collections: ['staff'],
    })
    const accounts = app.findCollectionByNameOrId('staff'), people = accounts.id
    // whose accounts can sign in to the dashboards
    $kv.set('_superdash/sign-in', [...($kv.get('_superdash/sign-in') ?? []), people])
    accounts.listRule = accounts.viewRule = anyone
    app.save(accounts)

    const changePictures = `${may('posts:all', 'pages')} || (${anyone} && ${mine('uploaded_by')})`
    app.save(
      new Collection({
        type: 'base',
        name: 'media',
        listRule: anyone,
        viewRule: anyone,
        createRule: `${anyone} && ${mine('uploaded_by')}`,
        updateRule: changePictures,
        deleteRule: changePictures,
        fields: [
          { type: 'file', name: 'file', required: true, maxSelect: 1, maxSize: 4 * 1024 * 1024, mimeTypes: images, thumbs: ['320x240'] },
          { type: 'text', name: 'alt', max: 300 },
          { type: 'relation', name: 'uploaded_by', collectionId: people, maxSelect: 1 },
          ...dates,
        ],
      }),
    )

    // Everyone's posts with posts:all, and one's own with posts:own. The hooks check posts:publish.
    const theirPosts = `${may('posts:all')} || (${may('posts:own')} && ${mine('author')})`
    const readPosts = `(status = "published" && published_at <= @now) || ${theirPosts}`
    app.save(
      new Collection({
        type: 'base',
        name: 'posts',
        listRule: readPosts,
        viewRule: readPosts,
        createRule: theirPosts,
        updateRule: theirPosts,
        deleteRule: theirPosts,
        fields: [
          { type: 'text', name: 'title', required: true, max: 200, presentable: true },
          slug,
          { type: 'text', name: 'excerpt', max: 400 },
          { type: 'text', name: 'cover', max: 300 }, // the address of an image in media, or ''
          { type: 'text', name: 'cover_alt', max: 300 },
          { type: 'json', name: 'body', maxSize: 300000 }, // see pb_hooks/pocketpress/document.ts
          { type: 'select', name: 'status', required: true, maxSelect: 1, values: ['draft', 'review', 'published'] },
          { type: 'date', name: 'published_at' },
          { type: 'relation', name: 'author', collectionId: people, maxSelect: 1 },
          ...dates,
        ],
        indexes: [
          'CREATE UNIQUE INDEX `idx_posts_slug` ON `posts` (`slug`)',
          'CREATE INDEX `idx_posts_status_published` ON `posts` (`status`, `published_at`)',
        ],
      }),
    )

    const editPages = may('pages'), readPages = `status = "published" || ${editPages}`
    app.save(
      new Collection({
        type: 'base',
        name: 'pages',
        listRule: readPages,
        viewRule: readPages,
        createRule: editPages,
        updateRule: editPages,
        deleteRule: editPages,
        fields: [
          { type: 'text', name: 'title', required: true, max: 200, presentable: true },
          slug,
          { type: 'text', name: 'description', max: 400 },
          { type: 'json', name: 'body', maxSize: 300000 },
          { type: 'bool', name: 'show_title' },
          { type: 'select', name: 'status', required: true, maxSelect: 1, values: ['draft', 'published'] },
          { type: 'bool', name: 'in_nav' },
          { type: 'text', name: 'nav_label', max: 40 }, // '' shows the title
          { type: 'number', name: 'nav_order', onlyInt: true }, // lower first
          ...dates,
        ],
        indexes: ['CREATE UNIQUE INDEX `idx_pages_slug` ON `pages` (`slug`)'],
      }),
    )

    // One record, made below: the site's settings.
    app.save(
      new Collection({
        type: 'base',
        name: 'site',
        listRule: '',
        viewRule: '',
        createRule: null,
        updateRule: editPages,
        deleteRule: null,
        fields: [
          { type: 'text', name: 'name', required: true, max: 80, presentable: true },
          { type: 'text', name: 'tagline', max: 200 },
          { type: 'select', name: 'theme', required: true, maxSelect: 1, values: ['paper', 'ink', 'bright'] },
          { type: 'relation', name: 'home', collectionId: app.findCollectionByNameOrId('pages').id, maxSelect: 1 }, // '' is the blog
          { type: 'text', name: 'blog_label', required: true, max: 40 },
          { type: 'bool', name: 'blog_in_nav' },
          { type: 'number', name: 'blog_order', onlyInt: true },
          { type: 'text', name: 'footer', max: 300 },
          { type: 'autodate', name: 'updated', onCreate: true, onUpdate: true },
        ],
      }),
    )
    const site = new Record(app.findCollectionByNameOrId('site'))
    site.set('id', 'pocketpresssite')
    site.load({ name: 'PocketPress', tagline: '', theme: 'paper', blog_label: 'Blog', blog_in_nav: true, blog_order: 10 })
    app.save(site)
  },
  (app) => {
    for (const name of ['site', 'pages', 'posts', 'media', 'staff']) app.delete(app.findCollectionByNameOrId(name))
  },
)
