import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useCheckoutPlan is what lo checkout of a workspace would do, with --hosts when hosts is set, read fresh each time its dialog opens. */
export function useCheckoutPlan(name: string, hosts: boolean, enabled: boolean) {
  return useQuery({
    queryKey: keys.checkoutPlan(name, hosts),
    queryFn: () => api.checkoutPlan(name, hosts),
    enabled,
    // Read again each time the dialog opens: ports change outside the dashboard.
    staleTime: 0,
    retry: false,
  })
}

/** useCheckouts are the canonical ports forwarded now and the aliases pointed at a workspace, and the workspace each reaches. */
export function useCheckouts() {
  return useQuery({ queryKey: keys.checkouts, queryFn: api.checkouts })
}

/** useCheckout is lo checkout: the template's ports forward to the workspace and its aliases reach it; hosts moves only the aliases. */
export function useCheckout(name: string, hosts: boolean) {
  const client = useQueryClient()

  return useMutation({ mutationFn: () => api.checkout(name, hosts), onSettled: () => refresh(client) })
}

/** useReleaseCheckout is lo checkout --release: every forwarded port and every alias is freed. */
export function useReleaseCheckout() {
  const client = useQueryClient()

  return useMutation({ mutationFn: api.releaseCheckout, onSettled: () => refresh(client) })
}

/** refresh reads again what a checkout or a release changes: the ports, the aliases and the workspaces they reach. */
function refresh(client: QueryClient) {
  return Promise.all([
    client.invalidateQueries({ queryKey: keys.checkouts }),
    client.invalidateQueries({ queryKey: keys.workspaces }),
  ])
}
