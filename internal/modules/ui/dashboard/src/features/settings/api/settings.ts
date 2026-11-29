import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** useSaveProxy writes the public URL settings; every public URL changes with them, so the lists refresh. */
export function useSaveProxy() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (p: c.ProxyConfig) => api.saveProxy(p),
    onSuccess: (s) => {
      client.setQueryData(keys.settings, s)
      void client.invalidateQueries({ queryKey: keys.workspaces })
      void client.invalidateQueries({ queryKey: keys.graph })
    },
  })
}

/**
 * useSetUsage turns recording of what workspaces use on or off. Every template's averages show or go with it, so the
 * templates refresh.
 */
export function useSetUsage() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (u: c.UsageConfig) => api.setUsage(u),
    onSuccess: (s) => {
      client.setQueryData(keys.settings, s)
      void client.invalidateQueries({ queryKey: keys.templates })
    },
  })
}

/** useRestartProxy is lo proxy restart: the proxy and the DNS server run again in new containers. */
export function useRestartProxy() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: api.restartProxy,
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.settings })
      void client.invalidateQueries({ queryKey: keys.graph })
    },
  })
}

/** useAbout is this localspace's version and build, without asking for a newer one. */
export function useAbout() {
  return useQuery({ queryKey: keys.about, queryFn: () => api.about(false) })
}

/** useCheckUpdate asks whether a newer localspace is out. */
export function useCheckUpdate() {
  return useMutation({ mutationFn: () => api.about(true) })
}
