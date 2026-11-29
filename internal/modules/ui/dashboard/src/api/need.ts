import { useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/**
 * useFetchNeed reads what starting a workspace's services, or all of them, takes against what this machine has free.
 * It asks every time: free memory and disk change by the second.
 */
export function useFetchNeed() {
  const client = useQueryClient()

  return (workspace: string, services: string[]) =>
    client.query({
      queryKey: keys.need(workspace, services),
      queryFn: () => api.need(workspace, services),
      staleTime: 0,
      gcTime: 0,
    })
}
