import { EventSource } from "eventsource"

import { sessionHeader, sessionSecret } from "@/lib/session.store"

/**
 * A browser keeps a page it has left for the back button, and with it the page's streams. Each one holds a
 * connection of the six a browser opens to a host, so three visits kept that way stopped the dashboard from
 * loading. A page that goes ends its streams; one that comes back loads again and opens new ones.
 */
const leaving = new AbortController()

window.addEventListener("pagehide", () => {
  leaving.abort()
})
window.addEventListener("pageshow", (shown) => {
  if (shown.persisted) {
    window.location.reload()
  }
})

/**
 * openStream follows a stream of server-sent events with the session in its header, which the browser's own
 * EventSource cannot send. Like the browser's, it reconnects by itself and resumes after the last event it got
 * (Last-Event-ID).
 */
export function openStream(path: string): EventSource {
  return new EventSource(path, {
    fetch: (input, init) => {
      const secret = sessionSecret()
      // The stream's own signal ends the request when the caller closes the stream.
      const closed: unknown = init.signal

      return fetch(input, {
        ...init,
        headers: secret === null ? init.headers : { ...init.headers, [sessionHeader]: secret },
        signal: closed instanceof AbortSignal ? AbortSignal.any([closed, leaving.signal]) : leaving.signal,
      })
    },
  })
}
