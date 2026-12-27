// The header's light/dark button. The site follows the system's setting until the reader picks a theme; the pick is kept
// in localStorage (`theme`) and applied before the page is drawn by the script in +layout.ejs's <head>. The colors are
// light-dark() pairs in site.css. window.siteTheme() is the theme on screen, for the giscus comments (docs.js), whose
// iframe is told of every change here.
;(() => {
  const root = document.documentElement
  const system = window.matchMedia('(prefers-color-scheme: dark)')
  const current = () => root.dataset.theme || (system.matches ? 'dark' : 'light')
  window.siteTheme = current

  const tellGiscus = () => {
    document
      .querySelector('iframe.giscus-frame')
      ?.contentWindow.postMessage({ giscus: { setConfig: { theme: current() } } }, 'https://giscus.app')
  }

  const apply = (theme) => {
    if (theme === 'light' || theme === 'dark') root.dataset.theme = theme
    else delete root.dataset.theme
    document.querySelector('meta[name="color-scheme"]').content = root.dataset.theme || 'light dark'
    tellGiscus()
  }

  document.addEventListener('click', (e) => {
    if (!e.target.closest?.('[data-theme-toggle]')) return
    const theme = current() === 'dark' ? 'light' : 'dark'
    apply(theme)
    try {
      localStorage.setItem('theme', theme)
    } catch (err) {}
  })

  system.addEventListener('change', tellGiscus)
  // giscus may have been loading when the theme changed
  document.addEventListener('load', (e) => e.target.matches?.('iframe.giscus-frame') && tellGiscus(), true)
  // picked in another tab, or while this page was in the back/forward cache
  window.addEventListener('storage', (e) => e.key === 'theme' && apply(e.newValue))
  window.addEventListener('pageshow', (e) => {
    if (!e.persisted) return
    try {
      apply(localStorage.getItem('theme'))
    } catch (err) {}
  })
})()
