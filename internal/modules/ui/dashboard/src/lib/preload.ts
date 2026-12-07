import { api } from "@/lib/api-client"
import { decode } from "@/lib/decode"
import type { Preload } from "@/lib/preload.types"
import { queryClient } from "@/lib/query-client"
import { sessionSecret } from "@/lib/session.store"

declare global {
  interface Window {
    /** loPreload is the request public/boot.js started while this script loaded: the answer's text, or null. */
    loPreload?: Promise<string | null>
  }
}

const none: Preload = { seq: 0, queries: [] }

let seq = 0

/** preloadSeq is the newest event the page's first data already holds; later events refresh the page. */
export function preloadSeq(): number {
  return seq
}

async function firstData(): Promise<Preload> {
  const early = await window.loPreload
  if (typeof early === "string") {
    return decode<Preload>(early)
  }

  // boot.js found no session, or one that has ended: the page has signed in since, so it asks now.
  return sessionSecret() === null ? none : api.preload(window.location.pathname)
}

/**
 * loadPreload puts the page's first data in the cache before the first render, so the page draws with its data and
 * sends no request for it. A page without a session, or whose request failed, loads its data itself.
 */
export async function loadPreload(): Promise<void> {
  let preload = none
  try {
    preload = await firstData()
  } catch {
    // The queries ask again and show what the server refused.
  }

  seq = preload.seq
  for (const q of preload.queries) {
    queryClient.setQueryData(q.key, q.data)
  }
}
