// The joey and its pocket from ../mark.svg, in parts, so a scene can put things between them.
const JOEY = `
  <path d="M196 168 C150 120 140 46 160 14 C196 34 236 96 240 150 Z" fill="#f08a4b"/>
  <path d="M316 168 C362 120 372 46 352 14 C316 34 276 96 272 150 Z" fill="#f08a4b"/>
  <path d="M204 146 C178 112 170 68 176 46 C196 64 220 102 224 138 Z" fill="#ffc7a3"/>
  <path d="M308 146 C334 112 342 68 336 46 C316 64 292 102 288 138 Z" fill="#ffc7a3"/>
  <ellipse cx="256" cy="214" rx="90" ry="104" fill="#f08a4b"/>
  <ellipse cx="256" cy="204" rx="40" ry="34" fill="#ffc7a3"/>
  <circle cx="220" cy="158" r="13" fill="#1b1f2e"/><circle cx="292" cy="158" r="13" fill="#1b1f2e"/>
  <circle cx="224" cy="153" r="4" fill="#fff"/><circle cx="296" cy="153" r="4" fill="#fff"/>
  <ellipse cx="256" cy="190" rx="14" ry="10" fill="#1b1f2e"/>`
const POCKET = `
  <path d="M84 226 H428 V392 L256 486 L84 392 Z" fill="#4f46e5" stroke="#4f46e5" stroke-width="28" stroke-linejoin="round"/>
  <path d="M92 254 H420 V382 L256 470 L92 382 Z" fill="none" stroke="#f4f1ea" stroke-opacity="0.7" stroke-width="6" stroke-dasharray="16 12" stroke-linejoin="round"/>
  <path d="M228 312 L262 288 V410" fill="none" stroke="#f4f1ea" stroke-width="30" stroke-linecap="round" stroke-linejoin="round"/>`
const paw = (x) => `<ellipse cx="${x}" cy="226" rx="34" ry="24" fill="#f08a4b"/>
  <path d="M${x - 12} 220 v12 M${x + 12} 220 v12" stroke="#c4602a" stroke-width="5" stroke-linecap="round"/>`
const put = (id, svg) => (document.getElementById(id).innerHTML = svg)

// Helpers for cards written as one template: scene(svg) draws the whole card.
const scene = (svg) => {
  document.body.innerHTML = `<svg viewBox="0 0 1200 630" width="1200" height="630" xmlns="http://www.w3.org/2000/svg">
    <defs><radialGradient id="glow"><stop offset="0" stop-color="#4f46e5" stop-opacity="0.55"/><stop offset="1" stop-color="#4f46e5" stop-opacity="0"/></radialGradient>
    <radialGradient id="warm"><stop offset="0" stop-color="#ffd25a" stop-opacity="0.45"/><stop offset="1" stop-color="#ffd25a" stop-opacity="0"/></radialGradient>
    <linearGradient id="metal" x2="0" y2="1"><stop offset="0" stop-color="#c3c9dd"/><stop offset="1" stop-color="#6d7593"/></linearGradient></defs>${svg}</svg>`
}
const at = (x, y, scale, svg, turn = 0) => `<g transform="translate(${x} ${y}) rotate(${turn}) scale(${scale})">${svg}</g>`
const MARK = JOEY + POCKET + paw(178) + paw(334)
const text = (x, y, size, fill, cls, words, anchor = 'middle') =>
  `<text x="${x}" y="${y}" font-size="${size}" fill="${fill}" class="${cls}" text-anchor="${anchor}">${words}</text>`
// A window or terminal with three buttons
const win = (w, h, bar, body, inner = '') => `<rect width="${w}" height="${h}" rx="16" fill="${body}"/>
  <path d="M0 48 V16 a16 16 0 0 1 16 -16 H${w - 16} a16 16 0 0 1 16 16 V48 Z" fill="${bar}"/>
  <circle cx="28" cy="24" r="8" fill="#f0645b"/><circle cx="54" cy="24" r="8" fill="#ffd25a"/><circle cx="80" cy="24" r="8" fill="#7ee0b5"/>${inner}`
