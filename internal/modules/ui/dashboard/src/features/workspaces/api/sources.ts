import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** useSourceHistory is where a service's code comes from, its unsaved work and latest commits. */
export function useSourceHistory(workspace: string, service: string) {
  return useQuery({
    queryKey: keys.source(workspace, service),
    queryFn: () => api.source(workspace, service),
  })
}

/** useCommit is one commit of a service's source, `lo commit`; a commit never changes, so it is fetched once. */
export function useCommit(workspace: string, service: string, sha: string | undefined) {
  return useQuery({
    queryKey: keys.commit(workspace, service, sha ?? ""),
    queryFn: () => api.commit(workspace, service, sha ?? ""),
    enabled: sha !== undefined,
    staleTime: Infinity,
  })
}

/**
 * useSet is lo set: picks map a repo to a branch or checkout and a service or resource to where it runs, attrs set the
 * attributes of its remote; force switches a worktree that holds unsaved work too.
 */
export function useSet(workspace: string) {
  return useWorkspaceChange(
    ({ picks, attrs, force }: { picks: Record<string, string>; attrs?: c.SetRequest["attrs"]; force: boolean }) =>
      api.set(workspace, picks, force, attrs)
  )
}
