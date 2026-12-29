import { useQuery } from "@tanstack/react-query"
import type { ElkNode } from "elkjs/lib/elk-api.js"

import { place } from "@/features/flow/api/elk.client"
import { api, keys } from "@/lib/api-client"

/** useGraph is lo graph: the proxy, every workspace and shared instance, and what reaches what. */
export function useGraph() {
  return useQuery({ queryKey: keys.graph, queryFn: api.graph })
}

/**
 * usePlaces is where ELK puts what is in root. The key is root itself, and not under the graph's: an event refreshes the
 * graph, but the layout runs again only when a box or a link came or went. The places of the graph before stay until
 * then, and view says which view they are of. Only the latest are kept, as those of a large graph take much memory.
 */
export function usePlaces(root: ElkNode | undefined, view: string) {
  return useQuery({
    queryKey: ["flow-places", root],
    queryFn: async ({ signal }) => (root ? { placed: await place(root, signal), view } : null),
    enabled: root !== undefined,
    placeholderData: (previous) => previous,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  })
}
