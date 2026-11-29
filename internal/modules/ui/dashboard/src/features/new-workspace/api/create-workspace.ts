import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { StartDeclined, useGuardedStart } from "@/hooks/use-guarded-start"
import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** useBranches lists each repo's branches of a template and what lo new takes for the match word. */
export function useBranches(template: string | undefined, match: string) {
  return useQuery({
    queryKey: keys.branches(template ?? "", match),
    queryFn: () => api.branches(template ?? "", match),
    enabled: template !== undefined,
    // The list follows the word as it is typed; the last one stays until the next arrives.
    placeholderData: (previous) => previous,
  })
}

/**
 * useCreateWorkspace is lo new, then lo up when start is set. It asks first when the machine looks short of memory or
 * disk for the start; declined, the workspace stays created and started says so.
 */
export function useCreateWorkspace() {
  const guarded = useGuardedStart()

  return useWorkspaceChange(async ({ request, start }: { request: c.NewRequest; start: boolean }) => {
    const workspace = await api.create(request)
    if (!start) {
      return { workspace, started: false }
    }

    try {
      await guarded(workspace.name, [], (anyway) => api.up(workspace.name, [], anyway))
    } catch (error) {
      if (error instanceof StartDeclined) {
        return { workspace, started: false }
      }

      throw error
    }

    return { workspace, started: true }
  })
}
