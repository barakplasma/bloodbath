// The first post: what PocketPress is and how to use it.
import { code, doc, h2, h3, image, ol, ul } from './blocks'
import { picture } from './media'

const themes = picture('themes.webp')

export const introducing = doc(
  'PocketPress is a blog and website you write in your browser. You get posts, pages, a picture library, three themes and logins for the people who write. It runs on your own computer or server, and everything is in one folder.',
  "It's a starter kit for [PocketOne](https://pocketone.dev), which is PocketBase with extensions. The site is a PocketOne app: a folder of files you can read and change. You write in the dashboard, where the kit adds a few screens. There's no build step and no other database or service to set up.",

  h2('Install it'),
  'You need a PocketOne release that lists `pocketpress` in `pocketone pages starters`. With Homebrew, on macOS or Linux:',
  code('bash', 'brew install pocketonehq/tap/pocketone\npocketone pages starters'),
  'The [installation page](https://pocketone.dev/docs/installation) has the other ways, Windows included. Then make a site, in a new folder called `myblog`:',
  code('bash', 'pocketone pages create myblog --starter pocketpress\ncd myblog\npocketone superuser upsert you@example.com your-password --dir ./pb_data\npocketone serve --dir ./pb_data'),
  'Use your own email address and a password of at least 8 characters in the third line. That makes you the superuser, the account that can do everything.',
  'To start the site again later, run the last line in the `myblog` folder. Keep `--dir ./pb_data` in it: it keeps your data in this folder. Without it, a `pocketone` started by its path, such as `~/Downloads/pocketone`, looks for the data beside itself.',
  "Your site is now at `http://127.0.0.1:8090`. It starts with this post and a few others. They're ordinary posts, so edit or delete them when you've seen enough.",

  h2('Sign in'),
  'Open `http://127.0.0.1:8090/_/login` and sign in with the email address and password from the third line. The sidebar has two items from PocketPress:',
  ul(
    '**Posts** is the blog. Its **Media** tab has the pictures.',
    '**Pages** is everything else, such as an About page. Its **Menu** and **Site** tabs have the menu, the name, the theme and the home page.',
  ),
  "The other items are PocketOne's own, and only superusers see them.",

  h2('Add people'),
  "You can write as the superuser. Other people get an account in the `staff` collection, which doesn't let them into the rest of the app:",
  ol(
    'In the sidebar, choose **Settings**, then **People**, then **Add person**.',
    'Fill in the email address, a name and a password.',
    'Tick a role, and save.',
  ),
  'They sign in at the same address as you, `/_/login`. There are three roles:',
  ul(
    '**Author** writes posts and uploads pictures. Someone else publishes the posts.',
    "**Editor** writes, changes and publishes everyone's posts, and approves the comments.",
    "**Admin** does what an editor does, and also has the pages, the menu and the site's settings. An admin isn't a superuser: the rest of the dashboard stays closed to them.",
  ),
  'To change what a role may do, or to make another one, open **Roles**, which is also in **Settings**. An author who has **Publish and unpublish the posts they may edit** ticked publishes their own.',

  h2('Write and publish'),
  'Choose **Posts**, then **Write a post**. Give it a title and start typing. The bar above the text has headings, lists, quotes, links, pictures and code.',
  '**Save** keeps it as a draft, which only its author and the editors and admins can see. **Save and preview** also shows it as it will look on the site. **Publish** puts it on the blog. To publish later, set a publish date in the future first.',
  'An author has **Send for review** where an editor has **Publish**. The post then has the status In review, and an editor or an admin publishes it.',
  "Readers who make an account can comment on a post. A reader's first comment waits under **Comments**, beside Posts, until you approve it. To close a post's comments, tick **Close comments** in its form. New accounts are confirmed by email, so your app has to be able to send it: **Comments** says so if it can't.",

  h2('Pages and the menu'),
  'A page has its own address, such as `/about`, and no date. Besides text and pictures it can have sections with a background, columns, buttons, callouts and a list of the latest posts. The home page of a new site is made this way. The [Blocks page](/blocks) shows each one.',
  'The **Menu** tab lists your published pages and the blog: choose which ones are in the menu, what they are called there, and their order. The **Site** tab has the home page, which is one of your pages or the blog.',

  h2('Use it from an agent'),
  "An AI agent can write for the site too. Give your MCP client the site's address with `/mcp` at the end. It opens the site in your browser. Choose the **staff** tab, sign in and click **Allow**.",
  'The agent can do what that account can do in the dashboard. If you make it an account of its own with the Author role, nothing it writes is on the site until someone publishes it.',

  h2('Themes'),
  image(themes.src, themes.alt, { caption: 'The same page in the three themes.', size: 'wide' }),
  "There are three themes: Paper, Ink and Bright. Choose one in **Pages**, on the **Site** tab, and the whole site changes. Each has light and dark colors, and follows the visitor's device. To change the colors or the fonts, edit `pb_pages/assets/site.css`.",

  h2('Where the files are'),
  code('text', [
    'myblog/',
    '  pb_data/                what you write, and the pictures',
    '  pb_pages/               the site: its pages, layout and styles',
    '  pb_pages/_superdash/    Posts and Pages in Superdash',
    '  pb_hooks/               the checks, shared code, and Posts and Pages in the classic dashboard',
    '  pb_migrations/          the collections and their rules',
    '  pocketone.yaml          settings, such as who may sign in to the dashboard',
  ].join('\n')),
  'When you change a file, reload the page to see it.',
  h3('Back it up'),
  'What you write is all in `pb_data`. **Backups** in the dashboard makes a zip of it, by hand or on a schedule.',

  h2('More'),
  ul(
    '[The PocketPress docs](https://pocketone.dev/docs/starters/pocketpress) have the scopes and roles, theming, and how to add a block of your own.',
    '[The code](https://github.com/pocketonehq/pocketone/tree/main/ext/pages/starters/pocketpress) is in the PocketOne repository, under the MIT license.',
  ),
)
