import { useAct } from "@/hooks/use-act"
import { useApproval } from "@/hooks/use-guarded-start"
import { api } from "@/lib/api-client"
import { withWarnings } from "@/utils/warnings"

/**
 * useStartContext is lo up --context. It asks first when the machine looks short of memory or disk for all the
 * workspaces of the context together. Its toasts also show on the page that the user went to since.
 */
export function useStartContext() {
  const approve = useApproval()

  return useAct(
    (context: string) => approve((allowDomains, _deps, anyway) => api.upContext(context, anyway, allowDomains)),
    (results, context) => {
      const failed = results.flatMap((r) => r.failed.map((unit) => `${r.workspace.name}/${unit}`))

      return withWarnings(
        failed.length > 0 ? `${failed.join(", ")} failed` : `The workspaces of ${context} are up`,
        results.flatMap((r) => r.warnings ?? [])
      )
    }
  )
}
