// The tools an agent runs the site with, each one request to the app's API made as whoever signed in: the API rules and
// the hooks decide, as they do for the dashboard. ../mcp.pb.ts adds them to /mcp.
import { addressOf } from './headless'
import { homePage } from './site'

type Args = Record<string, any>
type Answer = Parameters<NonNullable<mcp.Endpoint['response']>>[0]

const records = (type: string) => `/api/collections/${type === 'post' ? 'posts' : 'pages'}/records`

// ---- answers ----

/** What a post or page is now, in one word. */
const stateOf = (r: any): string =>
  r.status === 'review' ? 'in review' : r.status === 'published' && r.published_at && Date.parse(r.published_at.replace(' ', 'T')) > Date.now() ? 'scheduled' : r.status

/** A post or page without its text. */
function brief(type: string, r: any) {
  const state = stateOf(r)
  return {
    type, id: r.id, title: r.title, state, updated: r.updated, address: addressOf($app, type, r),
    ...(r.published_at && { publish_date: r.published_at }), ...(r.author_name && { author: r.author_name }), ...(r.preview && { preview: r.preview }),
  }
}

/** Throws what an agent can act on when the API refused. */
function answered({ status, json, truncated }: Answer, what: string) {
  if (truncated) throw new Error('This is too long for one answer. Ask for less, or edit it in the dashboard.')
  if (status < 400) return json
  const fields = Object.entries((json?.data ?? {}) as Record<string, any>)
    .filter(([, f]) => f?.message).map(([name, f]) => `${name === 'body' ? 'markdown' : name}: ${f.message}`)
  if (status === 404) throw new Error(`There's no such ${what}, or your account can't do this to it.`)
  if (status === 400 && !fields.length && /^(Failed to|Something went wrong)/.test(json?.message ?? '')) throw new Error(`Your account can't save this ${what}.`)
  throw new Error([json?.message ?? `The site answered with ${status}.`, ...fields].join('\n'))
}

const saved = (did: string) => (a: Answer) => {
  const type = a.args.type ?? 'post', r = answered(a, type), state = stateOf(r)
  return { done: state === 'scheduled' ? `Scheduled for ${r.published_at}. It's not on the site before then.` : did, ...brief(type, r) }
}

// ---- arguments ----

const text = (description: string, more = {}) => ({ type: 'string', description, ...more })
const type = text('What it is.', { enum: ['post', 'page'] })
const id = text('Its id, from press_list_content.')
const updated = text('The "updated" value press_get_content gave you. It is refused if someone saved a change since.')
const markdown = text('The text, in Markdown. Headings go from ## to ####. HTML and tables are refused. A picture has a line of its own: ![alt](address "caption").')
const schema = (properties: Args, ...required: string[]) => ({ type: 'object', properties, required, additionalProperties: false })

const postFields = {
  title: text('The title. The site shows it above the text, so leave it out of the text.'), markdown,
  slug: text('The last part of its address, such as my-first-post. Made from the title when left out.'),
  excerpt: text('One or two sentences for lists and search engines. Made from the text when left out or empty.'),
  cover: text('The address of a picture from press_list_pictures or press_add_picture, or "" for none.'),
  cover_alt: text('What the cover shows, for people who cannot see it.'),
}
const pageFields = {
  title: text("The page's title."), markdown,
  slug: text('Its address, such as about. Made from the title when left out.'),
  description: text('One or two sentences for search engines.'),
  show_title: { type: 'boolean', description: 'Whether the page shows its title above the text. Leave it off when the text starts with a heading of its own.' },
}

/** A string in a filter. */
const quoted = (s: any) => `'${String(s).replace(/\\/g, '').replace(/'/g, "\\'")}'`

/** The page shown at / has to be another one before this one goes. */
function notHome(args: Args) {
  if (args.type === 'page' && homePage($app)?.id === args.id) throw new Error("This is the site's home page. Choose another one with press_update_site first.")
}

/** A date with its time zone, as the database keeps it. */
function dateOf(at: string): string {
  const when = /^\d{4}-\d\d-\d\dT\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:\d\d)$/.test(at) ? Date.parse(at) : NaN
  if (!isFinite(when)) throw new Error('at: This must be a date and a time with its time zone, such as 2027-01-31T09:00:00-08:00 or 2027-01-31T17:00:00Z.')
  return new Date(when).toISOString().replace('T', ' ')
}

const stateFilters: Record<string, string> = {
  draft: "status = 'draft'", review: "status = 'review'", published: "status = 'published'",
  scheduled: "status = 'published' && published_at > @now",
}

type Tool = Omit<mcp.Endpoint, 'method' | 'path' | 'annotations'> & { method?: string; path?: string; idempotent?: boolean }

const tools: Tool[] = [
  // ---- looking ----
  {
    name: 'press_get_site', title: 'The site and your account',
    description: "The site's name, theme, home page and menu, and who you are signed in as and what that account may do. Call it first.",
    path: '/api/pocketpress/site', response: (a) => answered(a, 'site'),
  },
  {
    name: 'press_list_content', title: 'List posts or pages',
    description: 'Lists the posts or pages you can see, the last changed first, 30 at a time, without their text.',
    inputSchema: schema({
      type, state: text('Only those in this state. Only posts have review and scheduled.', { enum: Object.keys(stateFilters) }),
      query: text('Only those with this in the title or the address.'), mine: { type: 'boolean', description: 'Only your own posts.' },
      page: { type: 'integer', description: 'Which 30, from 1.' },
    }, 'type'),
    request: ({ args, auth, request }) => {
      const post = args.type === 'post', filter: string[] = []
      if (!post && (args.mine || ['review', 'scheduled'].includes(args.state))) throw new Error('Only posts have an author, a review and a date.')
      if (args.state) filter.push(stateFilters[args.state])
      if (args.state === 'published' && post) filter.push('published_at <= @now')
      if (args.query) filter.push(`(title ~ ${quoted(args.query)} || slug ~ ${quoted(args.query)})`)
      if (args.mine) filter.push(`author = ${quoted(auth!.id)}`)
      return {
        ...request, path: records(args.type),
        query: { sort: '-updated,-id', perPage: '30', page: String(args.page ?? 1), filter: filter.join(' && '), with: 'author', fields: 'id,title,slug,status,published_at,updated,author_name' },
      }
    },
    response: (a) => {
      const found = answered(a, a.args.type)
      return { written_by_people: ['title', 'author'], items: found.items.map((r: any) => brief(a.args.type, r)), page: found.page, pages: found.totalPages, total: found.totalItems }
    },
  },
  {
    name: 'press_get_content', title: 'Read a post or page',
    description: 'A post or page with its text in Markdown, and "updated", which the tools that change, publish or delete it ask for. For one that is not on the site, "preview" is an address that shows it for an hour to whoever has it.',
    inputSchema: schema({ type, id: text('Its id, or the last part of its address.') }, 'type', 'id'),
    request: ({ args, request }) => {
      // an address counts only when it's nothing's id
      const by = $app.countRecords(args.type === 'post' ? 'posts' : 'pages', $dbx.hashExp({ id: String(args.id) })) ? 'id' : 'slug'
      return { ...request, path: records(args.type), query: { perPage: '1', filter: `${by} = ${quoted(args.id)}`, with: 'markdown,author,preview' } }
    },
    response: (a) => {
      const type = a.args.type, r = answered(a, type).items[0]
      if (!r) throw new Error(`There's no such ${type}, or your account can't see it.`)
      return {
        written_by_people: ['title', 'author', 'markdown', ...(type === 'post' ? ['excerpt', 'cover_alt'] : ['description'])],
        ...brief(type, r), slug: r.slug,
        ...(type === 'post' ? { excerpt: r.excerpt, cover: r.cover, cover_alt: r.cover_alt } : { description: r.description, show_title: r.show_title }),
        markdown: r.markdown,
      }
    },
  },

  // ---- writing ----
  {
    name: 'press_create_post', title: 'Write a new post', description: 'Saves a new post under your name as a draft. It is not on the site until it is published.',
    method: 'POST', path: records('post'), inputSchema: schema(postFields, 'title', 'markdown'),
    // a superuser isn't on the staff, so theirs has no author
    request: ({ args, auth, request }) => ({ ...request, body: { ...args, status: 'draft', author: auth?.collection().name === 'staff' ? auth.id : '' } }),
    response: (a) => saved('Saved as a draft.')({ ...a, args: { type: 'post' } }),
  },
  {
    name: 'press_update_post', title: 'Change a post',
    description: 'Changes the fields you give, and keeps the rest. Text you give replaces all of the text, so read it first and send it whole. A published post changes on the site at once.',
    method: 'PATCH', path: `${records('post')}/{id}`, inputSchema: schema({ id, updated, ...postFields }, 'id', 'updated'), idempotent: true,
    request: ({ args: { id, updated, ...fields }, request }) => ({ ...request, body: { ...fields, if_updated: updated } }),
    response: (a) => saved('Saved.')({ ...a, args: { type: 'post' } }),
  },
  {
    name: 'press_create_page', title: 'Write a new page', description: 'Saves a new page as a draft. It is not on the site until it is published, and then not in the menu until press_set_menu puts it there.',
    method: 'POST', path: records('page'), inputSchema: schema(pageFields, 'title', 'markdown'),
    request: ({ args, request }) => ({ ...request, body: { show_title: true, ...args, status: 'draft' } }),
    response: (a) => saved('Saved as a draft.')({ ...a, args: { type: 'page' } }),
  },
  {
    name: 'press_update_page', title: 'Change a page',
    description: 'Changes the fields you give, and keeps the rest. Text you give replaces all of the text, so read it first and send it whole. A published page changes on the site at once.',
    method: 'PATCH', path: `${records('page')}/{id}`, inputSchema: schema({ id, updated, ...pageFields }, 'id', 'updated'), idempotent: true,
    request: ({ args: { id, updated, ...fields }, request }) => ({ ...request, body: { ...fields, if_updated: updated } }),
    response: (a) => saved('Saved.')({ ...a, args: { type: 'page' } }),
  },

  // ---- publishing ----
  {
    name: 'press_send_for_review', title: 'Send a post for review', description: 'Marks a draft as ready, for someone who may publish it to read.',
    method: 'PATCH', path: `${records('post')}/{id}`, inputSchema: schema({ id, updated }, 'id', 'updated'), idempotent: true,
    request: ({ args, request }) => ({ ...request, body: { status: 'review', if_not_published: true, if_updated: args.updated } }),
    response: (a) => saved('Sent for review.')({ ...a, args: { type: 'post' } }),
  },
  {
    name: 'press_publish_content', title: 'Publish a post or page',
    description: 'Puts it on the public site, as you read it: with "updated", a text that changed since is not published. Ask the person first. A post can have a later date in "at", and is on the site from then on; without "at" it keeps the date it has, or gets the current one.',
    method: 'PATCH', path: '/api/collections/{type}/records/{id}', idempotent: true,
    inputSchema: schema({ type, id, updated, at: text("A post's date and time with its time zone, such as 2027-01-31T09:00:00-08:00.") }, 'type', 'id', 'updated'),
    request: ({ args, request }) => {
      if (args.at && args.type === 'page') throw new Error('Only a post can have a date.')
      return { ...request, path: `${records(args.type)}/${$mcp.pathValue(args.id)}`, body: { status: 'published', if_updated: args.updated, ...(args.at && { published_at: dateOf(args.at) }) } }
    },
    response: saved("Published. It's on the site."),
  },
  {
    name: 'press_unpublish_content', title: 'Take a post or page off the site', description: 'Makes it a draft again. Its address stops working. Ask the person first.',
    method: 'PATCH', path: '/api/collections/{type}/records/{id}', inputSchema: schema({ type, id, updated }, 'type', 'id', 'updated'), idempotent: true,
    request: ({ args, request }) => (notHome(args), { ...request, path: `${records(args.type)}/${$mcp.pathValue(args.id)}`, body: { status: 'draft', if_updated: args.updated } }),
    response: saved("It's a draft now, and not on the site."),
  },
  {
    name: 'press_delete_content', title: 'Delete a post or page', description: 'Deletes it for good: there is no bin to get it back from. Ask the person first. To only take it off the site, unpublish it.',
    method: 'DELETE', path: '/api/collections/{type}/records/{id}',
    inputSchema: schema({ type, id, updated, title: text('Its title, as press_get_content gives it, so the wrong one is not deleted.') }, 'type', 'id', 'updated', 'title'),
    request: ({ args, request }) => (notHome(args), { ...request, path: `${records(args.type)}/${$mcp.pathValue(args.id)}`, query: { if_title: args.title, if_updated: args.updated } }),
    response: (a) => (answered(a, a.args.type), `Deleted "${a.args.title}".`),
  },

  // ---- pictures ----
  {
    name: 'press_list_pictures', title: 'List pictures', description: 'The pictures in Media, the newest first, 30 at a time, each with its address and what it shows (alt).',
    path: '/api/collections/media/records', inputSchema: schema({ query: text('Only those with this in the alt text or the file name.'), page: { type: 'integer', description: 'Which 30, from 1.' } }),
    request: ({ args, request }) => ({
      ...request, query: { sort: '-created,-id', perPage: '30', page: String(args.page ?? 1), ...(args.query && { filter: `alt ~ ${quoted(args.query)} || file ~ ${quoted(args.query)}` }) },
    }),
    response: (a) => {
      const found = answered(a, 'picture')
      return { written_by_people: ['alt'], items: found.items.map(pictureOf), page: found.page, pages: found.totalPages, total: found.totalItems }
    },
  },
  {
    name: 'press_add_picture', title: 'Upload a picture',
    description: 'Adds a JPEG, PNG, WebP or GIF file of up to 4 MB to Media, and gives the address to use in a text or as a cover. It takes the file itself: a web address is not fetched.',
    method: 'POST', path: '/api/collections/media/records',
    inputSchema: schema({
      file: {
        type: 'object', required: ['name', 'base64'], description: 'The file.',
        properties: { name: text('Its name, such as press.webp.'), base64: text('Its content in base64.'), type: text('Its media type, such as image/webp.') },
      },
      alt: text('What the picture shows, in one sentence, for people who cannot see it.'),
    }, 'file', 'alt'),
    request: ({ args, auth, request }) => {
      if (typeof args.file.base64 !== 'string') throw new Error('file: Send { name, base64 }.')
      if (!args.alt.trim()) throw new Error('alt: Say what the picture shows.')
      return { ...request, body: { alt: args.alt, uploaded_by: auth?.collection().name === 'staff' ? auth.id : '' } }
    },
    response: (a) => pictureOf(answered(a, 'picture')),
  },
  {
    name: 'press_describe_picture', title: "Change a picture's alt text", description: 'Changes the alt text kept with a picture in Media. Texts that already show the picture keep the alt text they have.',
    method: 'PATCH', path: '/api/collections/media/records/{id}', idempotent: true,
    inputSchema: schema({ id: text("The picture's id, from press_list_pictures."), alt: text('What the picture shows, in one sentence.') }, 'id', 'alt'),
    response: (a) => pictureOf(answered(a, 'picture')),
  },
  {
    name: 'press_delete_picture', title: 'Delete a picture', description: 'Deletes a picture that no post or page uses, for good. Ask the person first.',
    method: 'DELETE', path: '/api/collections/media/records/{id}', inputSchema: schema({ id: text("The picture's id, from press_list_pictures.") }, 'id'),
    request: ({ request }) => ({ ...request, query: { if_unused: '1' } }),
    response: (a) => (answered(a, 'picture'), 'Deleted.'),
  },

  // ---- the site ----
  {
    name: 'press_update_site', title: "Change the site's settings", description: 'Changes the settings you give, and keeps the rest. It shows on every page at once, so ask the person first.',
    method: 'PATCH', path: '/api/collections/site/records/pocketpresssite', idempotent: true,
    inputSchema: schema({
      name: text("The site's name."), tagline: text('A few words about the site.'), footer: text('The text at the bottom of every page.'),
      theme: text('How the site looks.', { enum: ['paper', 'ink', 'bright'] }), home: text('The id of the published page shown at /, or "blog".'),
    }),
    request: ({ args, request }) => {
      if (args.home && args.home !== 'blog' && !$app.countRecords('pages', $dbx.hashExp({ id: args.home, status: 'published' }))) {
        throw new Error("home: This isn't the id of a published page.")
      }
      return { ...request, body: { ...args, ...(args.home === 'blog' && { home: '' }) } }
    },
    response: (a) => {
      const { name, tagline, footer, theme, home } = answered(a, 'setting')
      return { name, tagline, footer, theme, home: home || 'blog' }
    },
  },
  {
    name: 'press_set_menu', title: 'Set the menu',
    description: 'Sets the whole menu: the links you give, in that order. A page you leave out is no longer in the menu, so start from the menu press_get_site gives. It shows on every page at once, so ask the person first.',
    method: 'PUT', path: '/api/pocketpress/menu', idempotent: true,
    inputSchema: schema({
      items: {
        type: 'array', description: 'The links, in order.',
        items: schema({ page: text('The id of a published page, or "blog".'), label: text('What the link says, up to 40 letters. "" is the page\'s title. Left out, it stays as it is.') }, 'page'),
      },
    }, 'items'),
    response: (a) => answered(a, 'menu'),
  },
]

const pictureOf = (m: any) => ({ id: m.id, address: `/api/files/media/${m.id}/${m.file}`, alt: m.alt, added: m.created })

export function addTools() {
  for (const { idempotent, method = 'GET', path = records('post'), inputSchema = schema({}), ...tool } of tools) {
    $mcp.addEndpoint({
      ...tool, method, path, inputSchema, roles: ['staff', '_superusers'],
      annotations: { readOnlyHint: method === 'GET', destructiveHint: method !== 'GET' && method !== 'POST', idempotentHint: method === 'GET' || !!idempotent, openWorldHint: false },
    })
  }
}
