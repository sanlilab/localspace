import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { api, keys } from "@/lib/api-client"

/** useSourceHistory is where a service's code comes from, its unsaved work and latest commits. */
export function useSourceHistory(workspace: string, service: string) {
  return useQuery({
    queryKey: keys.source(workspace, service),
    queryFn: () => api.source(workspace, service),
  })
}

/** useSetSource is lo set repo=ref; force switches a worktree that holds unsaved work too. */
export function useSetSource(workspace: string, repo: string) {
  return useWorkspaceChange(({ ref, force }: { ref: string; force: boolean }) =>
    api.set(workspace, { [repo]: ref }, force)
  )
}
