import { useMutation, useQuery, useQueryClient, type UseMutationOptions } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

// Workspaces and shared instances, which the layout, several features and every state change use.

/** useWorkspaces is every workspace on this machine, kept fresh by the events stream. */
export function useWorkspaces() {
  return useQuery({ queryKey: keys.workspaces, queryFn: api.workspaces })
}

/** useWorkspace is one workspace with its services, resources and sources. */
export function useWorkspace(name: string) {
  return useQuery({ queryKey: keys.workspace(name), queryFn: () => api.workspace(name) })
}

/** useSharedInstances is every shared instance and the workspaces that use it. */
export function useSharedInstances() {
  return useQuery({ queryKey: keys.shared, queryFn: api.shared })
}

/**
 * useRefreshWorkspaces refetches the workspaces and shared instances after a change; the events stream does too, this
 * covers a change that records no event.
 */
function useRefreshWorkspaces() {
  const client = useQueryClient()

  return () => {
    void client.invalidateQueries({ queryKey: keys.workspaces })
    void client.invalidateQueries({ queryKey: keys.shared })
  }
}

/**
 * useWorkspaceChange runs a change to workspaces, such as an up or a remove, and refreshes them when it ends. The
 * caller says what success and failure show, here or per call.
 */
// A defaults to void, so a change that takes nothing is called as mutate().
export function useWorkspaceChange<A = void, R = unknown>(
  fn: (args: A) => Promise<R>,
  outcome: Pick<UseMutationOptions<R, Error, A>, "onSuccess" | "onError"> = {}
) {
  const refresh = useRefreshWorkspaces()

  return useMutation({ mutationFn: fn, ...outcome, onSettled: refresh })
}
