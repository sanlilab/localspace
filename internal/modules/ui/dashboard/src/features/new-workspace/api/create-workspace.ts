import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { StartDeclined, useApproval, useGuardedUp } from "@/hooks/use-guarded-start"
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

/** Created is what lo new made, and whether lo up started it. */
interface Created {
  workspace: c.Workspace
  started: boolean
}

/**
 * useCreateWorkspace is lo new, then lo up when start is set. It asks first when the template has domains this
 * machine does not answer, and when the machine looks short of memory or disk for the start. Declined, a start leaves
 * the workspace created and started says so, and a domain leaves nothing created: the result is null.
 */
export function useCreateWorkspace() {
  const up = useGuardedUp()
  const approve = useApproval()

  return useWorkspaceChange(async ({ request, start }: { request: c.NewRequest; start: boolean }) => {
    let workspace: c.Workspace

    try {
      workspace = await approve((allowDomains) => api.create({ ...request, allowDomains }))
    } catch (error) {
      if (error instanceof StartDeclined) {
        return null
      }

      throw error
    }

    if (!start) {
      return { workspace, started: false } satisfies Created
    }

    try {
      await up(workspace.name)
    } catch (error) {
      if (error instanceof StartDeclined) {
        return { workspace, started: false } satisfies Created
      }

      throw error
    }

    return { workspace, started: true } satisfies Created
  })
}
