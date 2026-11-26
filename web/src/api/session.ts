import { api } from "./client"

/**
 * startSession turns the token `lo ui` put in the URL's fragment into the session cookie, then removes it from
 * the address bar and history. Without a token the page relies on the cookie of an earlier visit.
 */
export async function startSession(): Promise<void> {
  const token = new URLSearchParams(window.location.hash.slice(1)).get("token")
  if (token === null) {
    return
  }

  window.history.replaceState(
    null,
    "",
    window.location.pathname + window.location.search
  )
  await api.session(token)
}
