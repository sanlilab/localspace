/**
 * The session's secret lives in localStorage, which only this page's own origin reads: scheme, host and port. A
 * cookie would also go to every other port of the host, so to each service of a workspace that the browser opens
 * on 127.0.0.1, and one of them could use it to drive the dashboard. public/boot.js reads the same key.
 */
const key = "lo_session"

/** sessionHeader carries the secret on every request to the API. */
export const sessionHeader = "X-Lo-Session"

/**
 * sessionProtocol carries the secret for a WebSocket, to which a page can add no header: the page offers the
 * subprotocol sessionProtocol + secret next to the one it speaks. The secret never goes in a URL, which reverse
 * proxies log and the browser keeps in its history.
 */
export const sessionProtocol = "lo.session."

/** sessionSecret is the secret of this browser's session, or null before the first sign-in. */
export function sessionSecret(): string | null {
  return localStorage.getItem(key)
}

/** keepSession stores the secret that a sign-in answered with. */
export function keepSession(secret: string): void {
  localStorage.setItem(key, secret)
}
