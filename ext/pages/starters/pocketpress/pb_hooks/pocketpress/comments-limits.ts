// How often something may be done: a count for each kind and person, which starts again when its time is over. The counts
// are in the database, so parallel requests and a restarted app count on.

/** The limits, as [how often, in how many seconds]. */
export const limits = {
  // by the visitor's address
  'sign-up': [5, 3600],
  'forgot': [5, 3600],
  // the same two by a /48 of IPv6, which is what many providers give one customer
  'sign-up-net': [20, 3600],
  'forgot-net': [20, 3600],
  'sign-in': [20, 600], // that failed
  'comment': [10, 600],
  // by the visitor's address and the account together, so nobody can lock out somebody else
  'sign-in-as': [8, 600], // that failed
  // by the account
  'comment-by': [5, 600],
  'comment-by-day': [30, 86400],
  'name': [5, 86400],
  // emails, by who gets them, and all of them together
  'mail-to': [3, 3600],
  'mail-to-day': [5, 86400],
  'mail': [100, 3600], // but for the next ones
  'mail-reset': [100, 3600], // links for a new password, asked for on /account/forgot
} satisfies Record<string, [number, number]>

export type Limit = keyof typeof limits

const now = () => Math.floor(Date.now() / 1000)

const keyOf = (app: core.App, what: Limit, who: string): string =>
  $security.hs256(`pocketpress-limit/${what}/${who}`, app.findCachedCollectionByNameOrId('users').authToken.secret)

/**
 * A visitor's address as limits count it. PocketBase finds it (Settings > Requests says which proxy to trust). Someone
 * with IPv6 has a whole /64 of addresses, so that counts as one.
 */
export const visitor = (ip: string): string => (isIPv6(ip) ? ip.split(':').slice(0, 4).join(':') : ip)

/** The /48 of an IPv6 address, or '' for IPv4. */
export const network = (ip: string): string => (isIPv6(ip) ? ip.split(':').slice(0, 3).join(':') : '')

// they're written out in full, and an IPv4 address can be written as one of them
const isIPv6 = (ip: string): boolean => ip.split(':').length === 8 && !ip.startsWith('0000:0000:0000:0000:0000:ffff:')

function one(app: core.App, what: Limit, who: string): boolean {
  const [most, seconds] = limits[what], key = keyOf(app, what, who), time = now()
  const seen = arrayOf(new DynamicModel({ count: 0 })) as any
  app.db().newQuery('SELECT count FROM comment_limits WHERE key = {:key} AND ends > {:time}').bind({ key, time }).all(seen)
  if (seen.length && seen[0].count >= most) return false // most refusals end here, with nothing written
  const row = new DynamicModel({ count: 0 }) as any
  app.db().newQuery(`INSERT INTO comment_limits (key, count, ends) VALUES ({:key}, 1, {:ends})
    ON CONFLICT (key) DO UPDATE SET count = CASE WHEN ends > {:time} THEN count + 1 ELSE 1 END, ends = CASE WHEN ends > {:time} THEN ends ELSE {:ends} END
    RETURNING count`).bind({ key, time, ends: time + seconds }).one(row)
  if (row.count <= most) return true
  release(app, [[what, who]])
  return false
}

/** Counts something, unless one of its limits is reached: then nothing is counted, and it returns which one. */
export function take(app: core.App, list: [Limit, string][]): Limit | '' {
  for (let i = 0; i < list.length; i++) {
    if (!one(app, ...list[i])) {
      release(app, list.slice(0, i))
      return list[i][0]
    }
  }
  return ''
}

/** Takes back what take counted, for something that turned out not to count. */
export function release(app: core.App, list: [Limit, string][]) {
  for (const [what, who] of list) {
    app.db().newQuery('UPDATE comment_limits SET count = count - 1 WHERE key = {:key} AND count > 0').bind({ key: keyOf(app, what, who) }).execute()
  }
}

/** Removes the counts whose time is over. */
export function clearLimits(app: core.App) {
  app.db().newQuery('DELETE FROM comment_limits WHERE ends <= {:time}').bind({ time: now() }).execute()
}
