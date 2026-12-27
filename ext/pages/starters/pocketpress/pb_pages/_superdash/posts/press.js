// "Save and preview": saves without leaving the page, then opens the preview in a new tab. What's typed, and where, stays.
// Without this script the button saves, and the page that follows has a link to the preview.
{
  const form = document.querySelector('form[data-press]'), said = document.querySelector('[data-press-said]')
  // a button named "action" hides the form's own property
  const address = () => new URL(form.getAttribute('action'), location)
  let asIs // the button whose click goes the usual way

  form?.addEventListener('submit', async (e) => {
    const button = e.submitter
    if (!button?.matches('[data-preview]') || button === asIs) return
    e.preventDefault()
    const tab = window.open('', '_blank') // now, while it's still an answer to the click
    const body = new URLSearchParams(new FormData(form, button))
    let typed = false, res, page
    const typing = () => { typed = true }
    form.addEventListener('input', typing)
    button.disabled = true
    said.hidden = true
    try {
      res = await fetch(address(), { method: 'POST', body })
      page = new DOMParser().parseFromString(await res.text(), 'text/html')
    } catch {
      res = undefined
    }
    button.disabled = false
    form.removeEventListener('input', typing)
    const unsaved = () => form.dispatchEvent(new Event('input')) // superdash.js then asks before leaving
    const link = page?.querySelector('[data-preview-link]')
    if (link) {
      const at = new URL(res.url)
      if (tab) tab.location = link.href
      if (at.pathname !== address().pathname) { // a new one has a page of its own now
        if (typed) unsaved()
        return location.assign(at.pathname + (tab ? '' : at.search))
      }
      for (const name of ['was', 'slug', 'published_at']) {
        const here = form.elements[name], there = page.getElementsByName(name)[0]
        if (here && there && (name === 'was' || !here.value)) here.value = there.value
      }
      if (typed) unsaved()
      if (!tab) { // the browser didn't let it open
        said.replaceChildren('Saved. ', Object.assign(document.createElement('a'), { href: link.href, target: '_blank', textContent: 'Open the preview' }))
        said.hidden = false
      }
      return
    }
    tab?.close()
    if (res && res.status !== 401) { // it was refused: the same again, for the page that says why
      asIs = button
      return form.requestSubmit(button)
    }
    unsaved()
    said.textContent = res ? "You're signed out, so nothing was saved. Sign in in another tab, then save again here." : "The app didn't answer, so nothing was saved. Try again."
    said.hidden = false
  })
}
