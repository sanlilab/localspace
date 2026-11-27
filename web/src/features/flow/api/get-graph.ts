import { useQuery } from "@tanstack/react-query"

import { layout } from "@/features/flow/utils/layout"
import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** useGraph is lo graph: the proxy, every workspace and shared instance, and what reaches what. */
export function useGraph() {
  return useQuery({ queryKey: keys.graph, queryFn: api.graph })
}

/**
 * useGraphLayout places a graph's nodes for the scale the text size sets. ELK lays out asynchronously, and the result
 * lives under the graph's key, so a change that refreshes the graph lays it out again.
 */
export function useGraphLayout(graph: c.Graph | undefined, scale: number) {
  return useQuery({
    queryKey: [...keys.graph, "layout", graph, scale],
    queryFn: () => (graph ? layout(graph, scale) : null),
    enabled: graph !== undefined,
    placeholderData: (previous) => previous,
  })
}
