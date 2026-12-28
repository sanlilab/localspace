import { useQuery } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useProfiles is every profile that the services of the templates are in. */
export function useProfiles() {
  return useQuery({ queryKey: keys.profiles, queryFn: api.profiles })
}
