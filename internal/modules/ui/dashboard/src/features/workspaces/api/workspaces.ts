import { useQuery } from "@tanstack/react-query"

import type * as c from "@/types/api"
import { useAct } from "@/hooks/use-act"
import { useGuardedDown } from "@/hooks/use-guarded-down"
import { useGuardedUp } from "@/hooks/use-guarded-start"
import { api, keys } from "@/lib/api-client"
import { withWarnings } from "@/utils/warnings"

/** useDataSizes is how much data each resource holds, `lo db size`, measured again every half minute. */
export function useDataSizes(name: string) {
  return useQuery({
    queryKey: keys.dataSizes(name),
    queryFn: () => api.dataSizes(name),
    staleTime: 15_000,
    refetchInterval: 30_000,
  })
}

/** useWorkspaceActions are lo up, lo down and lo restart of one workspace, each reporting its outcome; up asks first when the
 * machine looks short of memory or disk for it, and down when other workspaces still use what it stops. */
export function useWorkspaceActions(name: string) {
  const up = useGuardedUp()
  const down = useGuardedDown()

  return {
    up: useAct(
      () => up(name),
      (r) => withWarnings(r.failed.length > 0 ? `${name}: ${r.failed.join(", ")} failed` : `${name} is up`, r.warnings)
    ),
    down: useAct(
      () => down(name),
      () => `${name} is down`
    ),
    restart: useAct(
      () => api.restartSome(name),
      (r) => (r.failed.length > 0 ? `${name}: ${r.failed.join(", ")} failed` : `${name} restarted`)
    ),
  }
}

/** removedMessage says what a removal did: the name removed, and what it left, which the user cleans up. */
export function removedMessage(r: c.Removal) {
  const left = r.leftovers ?? []

  return left.length > 0 ? `${r.workspace} removed, but: ${left.join("; ")}` : `${r.workspace} removed`
}

/** removeWorkspace is lo rm; force removes worktrees that hold unsaved work too. */
export function removeWorkspace(name: string, force: boolean) {
  return api.remove(name, force)
}

/** removeSharedInstance is lo shared rm; force removes worktrees that hold unsaved work too. */
export function removeSharedInstance(name: string, force: boolean) {
  return api.removeShared(name, force)
}

/** resetResource is lo db reset: the resource is made again from its seed. */
export function resetResource(workspace: string, resource: string) {
  return api.reset(workspace, resource)
}
