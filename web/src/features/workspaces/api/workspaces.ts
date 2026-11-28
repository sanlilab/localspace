import { useQuery } from "@tanstack/react-query"

import { useAct } from "@/hooks/use-act"
import { api, keys } from "@/lib/api-client"

/** useDataSizes is how much data each resource holds, `lo db size`, measured again every half minute. */
export function useDataSizes(name: string) {
  return useQuery({
    queryKey: keys.dataSizes(name),
    queryFn: () => api.dataSizes(name),
    staleTime: 15_000,
    refetchInterval: 30_000,
  })
}

/** useWorkspaceActions are lo up, lo down, lo restart and lo checkout of one workspace, each reporting its outcome. */
export function useWorkspaceActions(name: string) {
  return {
    up: useAct(
      () => api.up(name),
      (r) => (r.failed.length > 0 ? `${name}: ${r.failed.join(", ")} failed` : `${name} is up`)
    ),
    down: useAct(
      () => api.down(name),
      () => `${name} is down`
    ),
    restart: useAct(
      () => api.restartSome(name),
      (r) => (r.failed.length > 0 ? `${name}: ${r.failed.join(", ")} failed` : `${name} restarted`)
    ),
    checkout: useAct(
      () => api.checkout(name),
      (r) =>
        `${r.workspace} now has ${r.ports.map((p) => `${p.unit} on ${String(p.port)}`).join(", ") || "no ports"}` +
        (r.skipped ?? []).map((s) => `; skipped ${String(s.port)}, which ${s.units.join(", ")} all listen on`).join("")
    ),
  }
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
