import { api } from "@/lib/api-client"
import { keepSession } from "@/lib/session.store"

/**
 * startSession turns the one-time code that `lo ui` or `lo ui code` put in the URL's fragment, or the install token
 * given there by hand, into a session, whose secret it keeps (lib/session.store.ts), then removes it from the address
 * bar and history. Without either the page uses the session of an earlier visit.
 */
export async function startSession(): Promise<void> {
  const fragment = new URLSearchParams(window.location.hash.slice(1))
  const token = fragment.get("token")
  const code = fragment.get("code")
  if (token === null && code === null) {
    return
  }

  window.history.replaceState(null, "", window.location.pathname + window.location.search)
  const { session } = await api.session(code === null ? { token: token ?? "" } : { code })
  keepSession(session)
}
