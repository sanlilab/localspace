import { useQuery } from "@tanstack/react-query"

import { useWorkspaceChange } from "@/api/workspaces"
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

/** useCreateWorkspace is lo new, then lo up when start is set. */
export function useCreateWorkspace() {
  return useWorkspaceChange(async ({ request, start }: { request: c.NewRequest; start: boolean }) => {
    const w = await api.create(request)
    if (start) {
      await api.up(w.name)
    }

    return w
  })
}
