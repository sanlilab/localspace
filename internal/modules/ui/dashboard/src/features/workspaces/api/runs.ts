import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useRuns lists the logs a unit's earlier runs left. */
export function useRuns(workspace: string, unit: string) {
  return useQuery({ queryKey: keys.runs(workspace, unit), queryFn: () => api.runs(workspace, unit) })
}

/** useRunText is one earlier run's log as text; it loads only for a run. */
export function useRunText(workspace: string, unit: string, run: string | undefined) {
  return useQuery({
    queryKey: [...keys.runs(workspace, unit), run],
    queryFn: () => api.runText(workspace, unit, run ?? ""),
    enabled: run !== undefined,
  })
}

/** useRemoveRuns deletes one earlier run's log, or every one when given null. */
export function useRemoveRuns(workspace: string, unit: string) {
  const client = useQueryClient()

  return useMutation({
    mutationFn: (run: string | null) => api.removeRuns(workspace, unit, run ?? undefined),
    onSettled: () => client.invalidateQueries({ queryKey: keys.runs(workspace, unit) }),
  })
}

/** runURL is one kept run's log as plain text, to read or save. */
export function runURL(workspace: string, unit: string, run: string) {
  return api.runURL(workspace, unit, run)
}
