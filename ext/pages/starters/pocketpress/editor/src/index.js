// The editor in Superdash: in each <textarea data-press-editor="post|page">, and a picker (pictures.js) in each
// <input data-press-image>. classic.js is the same for PocketBase's own dashboard.
import { mount } from './mount.js'
import { cover } from './pictures.js'

for (const area of document.querySelectorAll('textarea[data-press-editor]')) mount(area)
for (const input of document.querySelectorAll('input[data-press-image]')) cover(input)
