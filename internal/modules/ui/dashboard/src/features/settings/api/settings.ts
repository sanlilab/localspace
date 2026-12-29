import { useMutation, useQuery, useQueryClient, type QueryKey } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/**
 * useSaveSettings is a change to the settings that answers with the settings now in force, which replace the cached
 * ones; the queries it changes, such as a list of what the settings affect, refresh.
 */
function useSaveSettings<V>(save: (value: V) => Promise<c.Settings>, affected: QueryKey[]) {
  const client = useQueryClient()

  return useMutation({
    mutationFn: save,
    onSuccess: (s) => {
      client.setQueryData(keys.settings, s)
      for (const queryKey of affected) {
        void client.invalidateQueries({ queryKey })
      }
    },
  })
}

/** useSaveProxy writes the public URL settings; every public URL changes with them, so the lists refresh. */
export function useSaveProxy() {
  return useSaveSettings((p: c.ProxyConfig) => api.saveProxy(p), [keys.workspaces, keys.graph])
}

/**
 * useSetUsage turns recording of what workspaces use on or off. Every template's averages show or go with it, so the
 * templates refresh.
 */
export function useSetUsage() {
  return useSaveSettings((u: c.UsageConfig) => api.setUsage(u), [keys.templates])
}

/** useSetNotify turns the desktop notifications of the supervisor on or off. */
export function useSetNotify() {
  return useSaveSettings((n: c.NotifyConfig) => api.setNotify(n), [])
}

/** useSetContext saves the pattern that takes the development context of a worktree workspace from its branch. */
export function useSetContext() {
  return useSaveSettings((x: c.ContextConfig) => api.setContext(x), [])
}

/**
 * useSetDirs saves where localspace clones the repos that templates give by URL and makes the worktrees of workspaces.
 * A template's summary shows where its repos are, so the templates refresh.
 */
export function useSetDirs() {
  return useSaveSettings((d: c.DirsConfig) => api.setDirs(d), [keys.templates])
}

/** useSetSupervisor installs the supervisor as a service that starts at login, or removes the service. */
export function useSetSupervisor() {
  return useSaveSettings((s: c.SupervisorConfig) => api.setSupervisor(s), [])
}

/** useAddDomain makes the DNS server answer the names of workspaces under a domain; their hosts list as they come. */
export function useAddDomain() {
  return useSaveSettings((name: string) => api.addDomain(name), [keys.workspaces])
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
  const client = useQueryClient()

  return useMutation({
    mutationFn: () => api.about(true),
    // What the check found also shows in the header.
    onSuccess: () => client.invalidateQueries({ queryKey: keys.update }),
  })
}
