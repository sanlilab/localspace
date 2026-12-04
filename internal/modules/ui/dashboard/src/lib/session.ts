import { api } from "@/lib/api-client"

/**
 * startSession turns the token `lo ui` put in the URL's fragment, or the one-time code of `lo ui code`, into the
 * session cookie, then removes it from the address bar and history. Without either the page relies on the cookie of
 * an earlier visit.
 */
export async function startSession(): Promise<void> {
  const fragment = new URLSearchParams(window.location.hash.slice(1))
  const token = fragment.get("token")
  const code = fragment.get("code")
  if (token === null && code === null) {
    return
  }

  window.history.replaceState(null, "", window.location.pathname + window.location.search)
  await api.session(code === null ? { token: token ?? "" } : { code })
}
