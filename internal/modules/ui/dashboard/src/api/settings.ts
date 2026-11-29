import { useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useSettings is this machine's settings and what of them still needs a one-time setup. */
export function useSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: api.settings })
}

/** useRefreshSettings reads the settings again, after a setup ran outside the page, such as in a terminal. */
export function useRefreshSettings() {
  const client = useQueryClient()

  return () => {
    void client.invalidateQueries({ queryKey: keys.settings })
  }
}
