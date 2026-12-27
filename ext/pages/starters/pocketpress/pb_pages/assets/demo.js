// The demo bar's reset time in the visitor's own time, with the minutes left.
const time = document.querySelector('[data-reset]')
const hour = 3600000

function show() {
  let reset = new Date(time.dateTime)
  while (reset <= Date.now()) reset = new Date(reset.getTime() + hour)
  time.dateTime = reset.toISOString()
  const minutes = Math.ceil((reset - Date.now()) / 60000)
  const clock = reset.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
  time.textContent = `${clock}, in ${minutes} ${minutes === 1 ? 'minute' : 'minutes'}`
}

if (time) {
  show()
  setInterval(show, 15000)
}
