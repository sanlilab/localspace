import { useQueries, type UseQueryResult } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
import { StartDeclined, useApproval, useGuardedUp } from "@/hooks/use-guarded-start"
import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"

/** useBranches lists the branches of each repo of the templates and what lo new takes for the match word. */
export function useBranches(templates: string[], match: string) {
  return useQueries({
    queries: templates.map((template) => ({
      queryKey: keys.branches(template, match),
      queryFn: () => api.branches(template, match),
    })),
    combine: ofAllRepos,
  })
}

/** ofAllRepos puts the repos of the templates in one list. A repo that several of them have is in it once. */
function ofAllRepos(results: UseQueryResult<c.RepoBranches[]>[]) {
  const repos = new Map(results.flatMap((r) => (r.data ?? []).map((b) => [b.repo, b] as const)))

  return { data: [...repos.values()], isPending: results.some((r) => r.isPending) }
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
