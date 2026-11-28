import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** usePlugins is lo plugin ls: the plugins installed on this machine, read again each time the list is shown. */
export function usePlugins() {
  return useQuery({ queryKey: keys.plugins, queryFn: api.plugins })
}

/** useInstallPlugin is lo plugin install; what the plugin provides is usable at once. */
export function useInstallPlugin() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (r: c.PluginInstall) => api.installPlugin(r),
    onSettled: () => refresh(client),
  })
}

/** useRemovePlugin is lo plugin rm; what the plugin provided stops being usable at once. */
export function useRemovePlugin() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (name: string) => api.removePlugin(name),
    onSettled: () => refresh(client),
  })
}

/** refresh reads again what a plugin changes: the list, and lo mcp's tools, which plugins add to. */
function refresh(client: QueryClient) {
  return Promise.all([
    client.invalidateQueries({ queryKey: keys.plugins }),
    client.invalidateQueries({ queryKey: keys.mcp }),
  ])
}
