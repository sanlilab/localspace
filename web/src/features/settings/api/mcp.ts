import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useMCP is whether lo mcp is on, the command an agent's client runs, and the tools a session offers now. */
export function useMCP() {
  return useQuery({ queryKey: keys.mcp, queryFn: api.mcp })
}

/** useSetMCP turns lo mcp on or off; off, running sessions refuse every call at once. */
export function useSetMCP() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (enabled: boolean) => api.setMCP(enabled),
    onSuccess: (info) => client.setQueryData(keys.mcp, info),
  })
}
