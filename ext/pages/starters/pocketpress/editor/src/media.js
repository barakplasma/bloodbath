// The Media screen's upload: pictures are sent one by one, and large ones are made smaller first. Without this script the
// form sends the files as they are.
import { el } from './dom.js'
import { upload } from './upload.js'

for (const form of document.querySelectorAll('form[data-press-upload]')) {
  const input = form.querySelector('input[type=file]'), submit = form.querySelector('button')
  const said = el('div', { 'aria-live': 'polite' })
  form.after(said)
  form.addEventListener('submit', (e) => {
    e.preventDefault()
    send([...input.files])
  })
  input.addEventListener('change', () => send([...input.files]))
  async function send(files) {
    if (!files.length || submit.disabled) return
    submit.disabled = input.disabled = true
    const problems = []
    let done = 0
    for (const file of files) {
      said.replaceChildren(el('p', {}, `Uploading ${done + problems.length + 1} of ${files.length}…`))
      try {
        await upload(file)
        done++
      } catch (e) {
        problems.push(e.message)
      }
    }
    if (!problems.length) return location.assign('/_/media/')
    submit.disabled = input.disabled = false
    form.reset()
    said.replaceChildren(el('div', { role: 'alert' }, el('ul', {}, problems.map((p) => el('li', {}, p))), done > 0 && el('p', {}, el('a', { href: '/_/media/' }, done === 1 ? 'Show the one that was uploaded' : `Show the ${done} that were uploaded`))))
  }
}
