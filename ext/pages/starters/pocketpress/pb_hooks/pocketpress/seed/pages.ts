import { button, callout, code, columns, doc, h2, h3, image, latestPosts, p, section, ul } from './blocks'
import { picture } from './media'

const press = picture('press.webp'), blocks = picture('blocks.webp')

/** The page a new site has at /. */
export const home = 'stockpage000001'

export const pages = [
  {
    id: home,
    title: 'A blog and CMS for PocketOne',
    slug: 'home',
    description: 'PocketPress is a blog and CMS for PocketOne. Write posts and pages in your browser, on your own server.',
    show_title: false,
    status: 'published',
    in_nav: true,
    nav_label: 'Home',
    nav_order: 0,
    body: doc(
      section('tint', 'wide', columns(
        [
          h2('Write your site in the browser'),
          "PocketPress has posts, pages, pictures and logins for the people who write. It's one PocketOne app, in one folder.",
          button('Read the introduction', '/blog/introducing-pocketpress'),
          button('See the blocks', '/blocks', { look: 'secondary' }),
        ],
        [image(press.src, press.alt)],
      )),
      section('plain', 'wide', columns(
        [h3('Posts'), 'Drafts, a review by an editor, and publishing now or on a date you choose.'],
        [h3('Pages'), 'Sections, columns, buttons and callouts, in an order you decide. This page is made of them.'],
        [h3('Roles'), "Authors write, editors publish, and admins also set up the site. None of them sees the rest of the app's data."],
      )),
      section('accent', 'text',
        h2('Install it', { align: 'center' }),
        p('One command makes the folder. Two more start the site.', { align: 'center' }),
        button('How to install it', '/blog/introducing-pocketpress', { align: 'center' }),
      ),
      section('plain', 'wide', h2('Latest posts'), latestPosts(3)),
    ),
  },
  {
    id: 'stockpage000002',
    title: 'Blocks',
    slug: 'blocks',
    description: 'Every block a page can have.',
    show_title: true,
    status: 'published',
    in_nav: true,
    nav_label: '',
    nav_order: 20,
    body: doc(
      'A page is made of blocks. Posts have text, pictures and code. Pages have those and everything below.',
      h2('Sections'),
      'A section has a background and a width. It can hold any other block.',
      section('tint', 'text', p('This section has the **tint** background.')),
      section('accent', 'text', p('This one has the **accent** background.')),
      section('dark', 'text', p('And this one is **dark**.')),
      h2('Columns'),
      'A row has two to four columns. On a phone they go under each other.',
      columns(
        [h3('One'), 'Columns can have text.'],
        [h3('Two'), image(blocks.src, blocks.alt)],
        [h3('Three'), ul('or a list', 'or anything else')],
      ),
      h2('Buttons'),
      button('A primary button', '/blog', { look: 'primary' }),
      button('A secondary button', '/about', { look: 'secondary' }),
      h2('Callouts'),
      'A callout sets a few lines apart, as a note, a tip or a warning.',
      callout('info', 'Something the reader should know.'),
      callout('tip', 'Something that helps.'),
      callout('warning', 'Something that can go wrong.'),
      h2('Latest posts'),
      'This block always shows the newest posts, one to twelve of them.',
      latestPosts(2),
    ),
  },
  {
    id: 'stockpage000003',
    title: 'About',
    slug: 'about',
    description: 'What this site runs on.',
    show_title: true,
    status: 'published',
    in_nav: true,
    nav_label: '',
    nav_order: 30,
    body: doc(
      'This site runs on PocketPress, a starter kit for [PocketOne](https://pocketone.dev). When the site is yours, use this page to say who you are and how to reach you.',
      h2('What PocketPress is made of'),
      ul(
        '**PocketOne** serves the site, keeps the posts and pictures, and has the dashboard. It is a community fork of [PocketBase](https://pocketbase.io), not affiliated with or endorsed by it.',
        '**The starter kit** is the site itself: its pages, its styles and its part of the dashboard, as files in your folder.',
      ),
      h2('For feed readers and scripts'),
      ul('An RSS feed at [/feed.xml](/feed.xml)', 'A sitemap at [/sitemap.xml](/sitemap.xml)', 'A JSON API for the posts and pages, with the same rules as the dashboard'),
      h2('Make a site like this one'),
      code('bash', 'pocketone pages create myblog --starter pocketpress'),
    ),
  },
]
