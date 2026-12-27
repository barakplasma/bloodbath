# The Markdown a text can have

## In posts and pages

| Block | Markdown |
|---|---|
| Heading | `## Heading`, `### Heading`, `#### Heading` |
| Paragraph | text with an empty line above and below |
| List | `- item` or `1. item`. Indent what belongs to an item. |
| Quote | `> text` |
| Code | a line of three backticks and the language, the code, and a line of three backticks |
| Line across | `---` |
| Picture | `![What it shows](/api/files/media/…/press.webp "Caption"){size=wide}` on a line of its own. `size` is `normal`, `wide` or `full`. |

In a line of text: `**bold**`, `*italic*`, `~~struck~~`, `` `code` ``, `[link](/about)` and `<https://example.com>`. A backslash at the end of a line starts a new line in the same paragraph.

`{align=center}` or `{align=right}` at the end of a paragraph or heading aligns it: `## Welcome {align=center}`.

A backslash before a sign shows the sign: `\*`, `\<`, `\[`.

## Only in pages

A section, a row of columns and a callout start with `:::` and a name, and end with a `:::` line. They can be inside each other.

```markdown
:::section{background=tint width=wide}
## Two ways to help {align=center}

:::columns
:::column
### Give

Every gift pays for seeds.

[Donate](/donate){button}
:::

:::column
### Come along

We meet on Saturdays.

[See the dates](/dates){button look=secondary}
:::
:::
:::

:::tip
Bring gloves.
:::

::latest-posts{count=3}
```

| Block | Settings |
|---|---|
| `:::section` | `background` is `plain`, `tint`, `accent` or `dark`. `width` is `text` or `wide`. |
| `:::columns` | two to four `:::column` blocks, and nothing else |
| `:::info`, `:::tip`, `:::warning` | none |
| `[Label](/address){button}` on a line of its own | `look` is `primary` or `secondary`. `align` is `left`, `center` or `right`. |
| `::latest-posts` | `count`, from 1 to 12 |

The first setting in each list is what you get without it. `count` is 3 without it.

## Refused

- HTML. Write `\<b>` or put it between backticks to show it.
- Tables. Use a list, or columns on a page.
- `#` headings: the title is the only one of its level.
- Pictures from another site, and pictures in the middle of a line.

## Lines that start with ::block

A line such as `::block {"type":"paragraph",…}` is a part of the text that Markdown has no form for. Leave it as it is. To change it, replace the whole line with Markdown of your own.
