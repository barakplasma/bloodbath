// What someone who moderates comments should know about the app's settings. Both dashboards show it.
import { commentsOn } from './comments'
import { openings } from './comments-accounts'
import { demoMode } from './demo'

const nameOf = (address: string): string => address.replace(/^https?:\/\/|(:\d+)?(\/.*)?$/g, '')

/** What stops new readers from making an account, or null. origin is the address the dashboard is opened at. */
export function mail(app: core.App, auth: core.Record, origin: string): { title: string; text: string } | null {
  if (demoMode() || !commentsOn(app)) return null
  const open = openings(app), who = auth.isSuperuser() ? 'You can' : 'A superuser can'
  if (!open.any) {
    return { title: "New readers can't make an account", text: `The app can't send email, which a new account needs to confirm its address. ${who} set up an SMTP server under Settings, Sender and server.` }
  }
  // the emails' links start with the app's own address, never with one a visitor could make up
  const { appURL } = app.settings().meta, hostname = nameOf(origin), local = ['localhost', '127.0.0.1', '[::1]']
  if (open.email && !local.includes(hostname) && nameOf(appURL) !== hostname) {
    return { title: 'Links in emails may go to the wrong address', text: `The emails to new readers link to ${appURL}. If the site is somewhere else, ${who[0].toLowerCase() + who.slice(1)} change the application URL under Settings, General.` }
  }
  return null
}

/** Says that the limits count every visitor as one: a proxy sends the requests, and the app isn't told which one to trust. */
export function proxy(app: core.App, auth: core.Record, sent: (header: string) => string | undefined): { title: string; text: string; link: boolean } | null {
  if (demoMode() || !commentsOn(app) || app.settings().trustedProxy.headers.length) return null
  const header = ['CF-Connecting-IP', 'Fly-Client-IP', 'X-Real-IP', 'X-Forwarded-For'].find((name) => sent(name))
  if (!header) return null
  const link = auth.isSuperuser()
  return {
    title: 'All visitors count as one', link,
    text: `The site is behind a proxy, and the limits on sign-ins, new accounts and comments use the proxy's address. The visitor's own seems to be in the header ${header}.${link ? '' : ' A superuser can name the header in the settings.'}`,
  }
}
