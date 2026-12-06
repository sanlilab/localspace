import { useQuery } from "@tanstack/react-query"

import { useAct } from "@/hooks/use-act"
import { api, keys } from "@/lib/api-client"

/** useSnapshots lists a workspace's snapshots, `lo snapshot ls`, newest first. */
export function useSnapshots(workspace: string) {
  return useQuery({ queryKey: keys.snapshots(workspace), queryFn: () => api.snapshots(workspace) })
}

/**
 * useTakeSnapshot is `lo snapshot`: the data of the named resources, or of every resource when none is named, is
 * saved under a name, the time when it is empty.
 */
export function useTakeSnapshot(workspace: string) {
  return useAct(
    ({ name, resources }: { name: string; resources: string[] }) => api.snapshot(workspace, name, resources),
    (s) => {
      const skipped = s.resources.filter((r) => r.skipped).map((r) => r.name)

      return `Snapshot ${s.name} saved${skipped.length > 0 ? `, ${skipped.join(", ")} skipped` : ""}`
    }
  )
}

/** removeSnapshot is `lo snapshot rm`. */
export function removeSnapshot(workspace: string, name: string) {
  return api.removeSnapshot(workspace, name)
}

/** restoreSnapshot is `lo restore`: the snapshot's data, of the named resources or all of them, replaces what runs. */
export function restoreSnapshot(workspace: string, name: string, resources: string[]) {
  return api.restore(workspace, name, resources)
}
