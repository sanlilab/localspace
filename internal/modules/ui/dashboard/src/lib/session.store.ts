/**
 * The session's secret lives in localStorage, which only this page's own origin reads: scheme, host and port. A
 * cookie would also go to every other port of the host, so to each service of a workspace that the browser opens
 * on 127.0.0.1, and one of them could use it to drive the dashboard.
 */
const key = "lo_session"

/** sessionSecret is the secret of this browser's session, or null before the first sign-in. */
export function sessionSecret(): string | null {
  return localStorage.getItem(key)
}

/** keepSession stores the secret that a sign-in answered with. */
export function keepSession(secret: string): void {
  localStorage.setItem(key, secret)
}

/**
 * withSession adds the session to the URL of a stream: EventSource and WebSocket cannot send the header that every
 * other request carries.
 */
export function withSession(path: string): string {
  const secret = sessionSecret()
  if (secret === null) {
    return path
  }

  return `${path}${path.includes("?") ? "&" : "?"}session=${encodeURIComponent(secret)}`
}
