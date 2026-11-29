import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useCheckoutPlan is what lo checkout of a workspace would do, read fresh each time its dialog opens. */
export function useCheckoutPlan(name: string, enabled: boolean) {
  return useQuery({
    queryKey: keys.checkoutPlan(name),
    queryFn: () => api.checkoutPlan(name),
    enabled,
    // Read again each time the dialog opens: ports change outside the dashboard.
    staleTime: 0,
    retry: false,
  })
}

/** useCheckouts are the canonical ports forwarded now and the workspace each reaches. */
export function useCheckouts() {
  return useQuery({ queryKey: keys.checkouts, queryFn: api.checkouts })
}

/** useCheckout is lo checkout: the template's ports forward to the workspace. */
export function useCheckout(name: string) {
  const client = useQueryClient()

  return useMutation({ mutationFn: () => api.checkout(name), onSettled: () => refresh(client) })
}

/** useReleaseCheckout is lo checkout --release: every forwarded port is freed. */
export function useReleaseCheckout() {
  const client = useQueryClient()

  return useMutation({ mutationFn: api.releaseCheckout, onSettled: () => refresh(client) })
}

/** refresh reads again what a checkout or a release changes: the ports and the workspaces they reach. */
function refresh(client: QueryClient) {
  return Promise.all([
    client.invalidateQueries({ queryKey: keys.checkouts }),
    client.invalidateQueries({ queryKey: keys.workspaces }),
  ])
}
