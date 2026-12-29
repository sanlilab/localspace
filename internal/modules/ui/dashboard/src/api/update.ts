import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** often is how soon to ask again while an update runs, and seldom while none does. */
const often = 500
const seldom = 30 * 60_000
/** patience is how long the new localspace may take to answer in place of the old one. */
const patience = 60_000

/**
 * useUpdateState is the newer releases and how far an update is. While one runs it keeps asking, also when the server
 * does not answer: the new localspace is taking its place. When none answers for a while, the update is lost.
 */
export function useUpdateState() {
  const { data, dataUpdatedAt, errorUpdatedAt } = useQuery({
    queryKey: keys.update,
    queryFn: api.update,
    refetchInterval: (query) => (query.state.data?.progress ? often : seldom),
    refetchIntervalInBackground: true,
  })

  return { update: data, lost: data?.progress !== undefined && errorUpdatedAt - dataUpdatedAt > patience }
}

/** useStartUpdate is lo self-update; useUpdateState then follows it. */
export function useStartUpdate() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: api.startUpdate,
    onSuccess: (started) => {
      client.setQueryData(keys.update, started)
    },
  })
}
