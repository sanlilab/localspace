import type { QueryClient } from "@tanstack/react-query"

import { decode } from "@/lib/decode"

/** Preload is the data lo ui serve wrote into index.html for the first render (internal/modules/ui/preload.go). */
interface Preload {
  /** seq is the newest event before the data was read: events up to it are already in the data. */
  seq: number
  queries: { key: string[]; data: unknown }[]
}

const text = document.querySelector("#lo-preload")?.textContent

/** preload is the page's preloaded data; it is empty before the first session and under pnpm dev. */
export const preload: Preload = text ? decode<Preload>(text) : { seq: 0, queries: [] }

/** seedQueries puts the preloaded data in the cache, so the first render shows it without a request. */
export function seedQueries(client: QueryClient) {
  for (const q of preload.queries) {
    client.setQueryData(q.key, q.data)
  }
}
