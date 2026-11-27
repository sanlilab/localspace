import { useQuery } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useTemplates is every template in the directories config.yaml lists, with its problem count. */
export function useTemplates() {
  return useQuery({ queryKey: keys.templates, queryFn: api.templates })
}
