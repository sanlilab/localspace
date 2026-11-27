import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useSecrets lists the stored secrets' paths, never their values. */
export function useSecrets() {
  return useQuery({ queryKey: keys.secrets, queryFn: api.secrets })
}

/** useSetSecret is lo secret set. */
export function useSetSecret() {
  const client = useQueryClient()

  return useMutation({
    mutationFn: ({ path, value }: { path: string; value: string }) => api.setSecret(path, value),
    onSettled: () => client.invalidateQueries({ queryKey: keys.secrets }),
  })
}
