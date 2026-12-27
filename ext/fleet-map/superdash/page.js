// Keeps the map up to date: from edge.traffic/v1 it loads the edges every 10 seconds, and follows the stream.
{
  const problem = document.querySelector('[data-problem]')
  const wrong = (text) => {
    problem.textContent = text
    problem.hidden = !text
  }

  // ---- the API, as the signed-in superuser ----

  let token = '', tokenUntil = 0
  async function api(path, signal) {
    if (Date.now() > tokenUntil) {
      const res = await fetch('/_/fleet-map/token', { method: 'POST', signal })
      if (res.status === 401) throw Object.assign(new Error('You are signed out. Load the page again to sign in.'), { signedOut: true })
      if (!res.ok) throw new Error(`The app refused this page's sign-in (${res.status}).`)
      token = (await res.json()).token
      tokenUntil = Date.now() + 45000 // it lasts a minute
    }
    const res = await fetch(`/api/_c/${path}`, { headers: { Authorization: token }, signal })
    if (!res.ok) throw new Error(`The app refused a request (${res.status}).`)
    return res
  }

  // ---- live requests ----

  const samples = [] // { at, total, drawn }, of the last 5 seconds
  let live = false
  function rate() {
    while (samples.length && performance.now() - samples[0].at > 5000) samples.shift()
    if (!live) return ''
    if (!samples.length) return 'Waiting for the edges to send live requests…'
    const each = (key) => {
      const n = samples.reduce((sum, s) => sum + s[key], 0) / 5
      return n >= 10 ? Math.round(n).toLocaleString() : n.toFixed(1)
    }
    return `Live requests: ${each('total')} a second in the whole fleet, ${each('drawn')} of them drawn.`
  }

  function heard(event) {
    for (const counts of event.edges ?? []) fleetMap.counts(counts)
    if (event.counts) fleetMap.counts(event.counts)
    if (event.sample) {
      const { edge, total, requests = [] } = event.sample
      samples.push({ at: performance.now(), total, drawn: requests.length })
      fleetMap.shoot(edge, requests)
    }
  }

  async function follow(signal) {
    const res = await api('edge.traffic/v1/stream', signal)
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
    live = true
    for (let rest = ''; ;) {
      const { value, done } = await reader.read()
      if (done) return
      const events = (rest + value).split('\n\n')
      rest = events.pop()
      for (const text of events) {
        const data = /^data: ?(.*)$/m.exec(text)?.[1]
        if (!data) continue
        if (/^event: ?error$/m.test(text)) throw new Error(JSON.parse(data).message)
        heard(JSON.parse(data))
      }
    }
  }

  // ---- while the page is shown ----

  // Following the stream is what makes every edge send samples, so a tab in the background doesn't.
  const loadEdges = async (signal) => fleetMap.fleet(await (await api('edge.traffic/v1/edges', signal)).json())
  let stop
  async function run() {
    const { signal } = (stop = new AbortController())
    const refresh = setInterval(() => loadEdges(signal).catch(() => {}), 10000) // the stream says what's wrong
    for (let retry = 0; !signal.aborted; retry++) {
      const since = Date.now()
      try {
        await loadEdges(signal)
        wrong('')
        await follow(signal)
      } catch (e) {
        if (signal.aborted) break
        wrong(e.signedOut ? e.message : `${e instanceof TypeError ? "The app doesn't answer." : e.message} Trying again…`)
        if (e.signedOut) break
      }
      if (signal.aborted) break
      live = false
      if (Date.now() - since > 30000) retry = 0
      await new Promise((next) => setTimeout(next, Math.min(30000, 1000 * 2 ** retry)))
    }
    clearInterval(refresh)
  }
  document.addEventListener('visibilitychange', () => {
    stop?.abort()
    live = false
    if (!document.hidden) run()
  })

  if (!document.hidden) run()
  setInterval(() => fleetMap.draw(rate()), 1000)
}
