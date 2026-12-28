// The stock pictures, which are the files beside this one.
export const pictures = `${__hooks}/pocketpress/seed`

export const media = [
  { id: 'stockmedia00001', name: 'press.webp', alt: 'A drawing of a printing press with three printed sheets coming out of it' },
  { id: 'stockmedia00002', name: 'blocks.webp', alt: 'A drawing of a page made of blocks, with one block being moved' },
  { id: 'stockmedia00003', name: 'review.webp', alt: 'A drawing of a post in three steps: draft, in review and published' },
  { id: 'stockmedia00004', name: 'themes.webp', alt: 'A drawing of the same page in three themes' },
]

/** A picture's address and what it shows. */
export function picture(name: string): { src: string; alt: string } {
  const m = media.find((m) => m.name === name)!
  return { src: `/api/files/media/${m.id}/${name}`, alt: m.alt }
}
