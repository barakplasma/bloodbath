import { code, doc, h2, h3, image, ol, quote, rule, ul } from './blocks'
import { introducing } from './introducing'
import { picture } from './media'

const blocks = picture('blocks.webp'), review = picture('review.webp')
const cover = (name: string) => ({ cover: picture(name).src, cover_alt: picture(name).alt })

type Post = {
  id: string; title: string; slug: string; excerpt: string; cover: string; cover_alt: string; body: any
  status: 'draft' | 'review' | 'published'; published_at: string
  by: 'editor' | 'author' // which login wrote it, in a demo
}

export const posts: Post[] = [
  {
    id: 'stockpost000001',
    title: 'Introducing PocketPress',
    slug: 'introducing-pocketpress',
    excerpt: 'A blog and CMS that runs on PocketOne: what it is, how to install it and how to use it.',
    ...cover('press.webp'),
    status: 'published',
    published_at: '2026-12-26 16:00:00.000Z',
    by: 'editor',
    body: introducing,
  },
  {
    id: 'stockpost000002',
    title: 'What a post can have in it',
    slug: 'what-a-post-can-have-in-it',
    excerpt: 'Headings, lists, quotes, pictures and code, all in one post.',
    ...cover('blocks.webp'),
    status: 'published',
    published_at: '2026-12-24 16:00:00.000Z',
    by: 'editor',
    body: doc(
      'This post uses everything the editor has for posts. Open it in the dashboard to see how each part was made.',
      h2('Text'),
      'Text can be **bold**, *italic* or `code`, and it can have [links](/about). Headings divide a long post into parts.',
      h3('Lists'),
      'A list with bullets is for things in any order:',
      ul('a word', 'a sentence', ['an item with a list of its own', ul('like this', 'and this')]),
      'A numbered list is for steps:',
      ol('Write the post.', 'Look at the preview.', 'Publish it.'),
      h3('Quotes'),
      quote('A quote stands apart from the text around it.'),
      h2('Pictures'),
      'Add a picture from Media, or upload one from the post. It can have a caption, and it can be as wide as the text, wider, or as wide as the window.',
      image(blocks.src, blocks.alt, { caption: 'This one is set to wide.', size: 'wide' }),
      "Say what's in the picture when you upload it. Screen readers read that text aloud.",
      h2('Code'),
      'A code block keeps its spaces and line breaks. This one asks a site made with PocketPress for its three newest posts:',
      code('bash', "curl 'http://127.0.0.1:8090/api/collections/posts/records?perPage=3&sort=-published_at&fields=title,slug'"),
      rule,
      'The line above this sentence is also something you can add.',
    ),
  },
  {
    id: 'stockpost000003',
    title: 'From draft to published',
    slug: 'from-draft-to-published',
    excerpt: 'The three states of a post, and who can change them.',
    ...cover('review.webp'),
    status: 'published',
    published_at: '2026-12-22 16:00:00.000Z',
    by: 'editor',
    body: doc(
      'Every post is in one of three states.',
      ul(
        '**Draft:** its author and the editors can see it in the dashboard.',
        '**In review:** the author is done, and an editor can publish it. The author can still change it.',
        '**Published:** everyone can read it, from its publish date on.',
      ),
      h2('Who does what'),
      "An author writes their own posts and sends them for review. Once a post is published, its author can't change it any more.",
      'An editor can change and publish every post, and can take one back to draft, which removes it from the site. An admin can do that too, and also has the pages, the menu and the theme.',
      'Author, editor and admin are the roles a new site has. A superuser can change what each one may do, and make others, in the dashboard under **Settings**.',
      h2('The rules are in the database'),
      "The dashboard leaves out the buttons an account can't use, but that isn't what stops it. These are rules on the `posts` collection, so they also hold for a script that uses the API. This is the one for changing a post, from `pb_migrations`:",
      code('js', 'const may = (scope) =>\n  `(@request.auth.collectionName = "staff" && @request.auth.scopes ?= "${scope}")`\n\nupdateRule: `${may("posts:all")} || (${may("posts:own")} && author = @request.auth.id)`'),
      'Publishing is checked in `pb_hooks/pocketpress.pb.ts`, which sees a post both before and after a change.',
      'A superuser can change the rules in the dashboard: **Collections**, then **posts**, then **Rules**.',
    ),
  },
  {
    id: 'stockpost000004',
    title: 'Choosing pictures for a post',
    slug: 'choosing-pictures-for-a-post',
    excerpt: 'Which files work, how big they can be, and what the description is for.',
    cover: '',
    cover_alt: '',
    status: 'review',
    published_at: '',
    by: 'author',
    body: doc(
      'Media takes JPEG, PNG, WebP and GIF files of up to 4 MB.',
      h2('The size'),
      'A picture 1600 pixels wide is enough for most screens. The cover is also the picture that other sites show with a link to your post.',
      image(review.src, review.alt, { caption: 'This drawing is 1600 by 900 pixels. Saved as WebP, the file is 8 KB.' }),
      h2('The description'),
      "Each picture has a line that says what it shows. It's for people who can't see the picture, so describe what matters for the post. Leave it empty when the picture is only decoration.",
    ),
  },
  {
    id: 'stockpost000005',
    title: 'Changing the menu',
    slug: 'changing-the-menu',
    excerpt: 'How to choose what the menu has, and in what order.',
    cover: '',
    cover_alt: '',
    status: 'draft',
    published_at: '',
    by: 'editor',
    body: doc(
      "This draft is here so the dashboard has one to show. Finish it, or delete it.",
      ul('Which pages are in the menu', 'The order, and the names in the menu', 'Where the blog goes'),
    ),
  },
]
