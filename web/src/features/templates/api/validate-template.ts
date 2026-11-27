import { useQuery } from "@tanstack/react-query"

import { api, keys } from "@/lib/api-client"

/** useTemplateReport is lo template validate: each problem of a template at its line; it loads only when enabled. */
export function useTemplateReport(template: string, enabled: boolean) {
  return useQuery({
    queryKey: [...keys.templates, template, "validate"],
    queryFn: () => api.validate(template),
    enabled,
  })
}
