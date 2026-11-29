import { useMutation, useQuery, useQueryClient, type UseMutationOptions } from "@tanstack/react-query"

import type * as c from "@/types/api"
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

/** sharedName is how a shared instance is named: its service at its ref, as a unit that runs in it reports it. */
export function sharedName(i: c.SharedInstance) {
  return `${i.service}@${i.ref}`
}

/**
 * useOwnerId gives the owner of a unit's usage, for a workspace: the workspace itself, or for a unit that runs in a
 * shared instance (named by `shared`) the instance's ID, which the instance list holds.
 */
export function useOwnerId(workspaceId: string) {
  const shared = useSharedInstances()

  return (instance: string | undefined) =>
    instance ? (shared.data?.find((i) => sharedName(i) === instance)?.id ?? "") : workspaceId
}

/** workspacesOf is the workspaces made from a template, none while they load. */
export function workspacesOf(workspaces: c.Workspace[] | undefined, template: string) {
  return (workspaces ?? []).filter((w) => w.template === template)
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
