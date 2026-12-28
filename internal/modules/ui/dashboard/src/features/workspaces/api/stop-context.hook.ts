import { useAct } from "@/hooks/use-act"
import { useGuardedStop } from "@/hooks/use-guarded-down"
import { api } from "@/lib/api-client"

/** useStopContext is lo down --context. It asks first when a workspace outside the context still uses one of them. */
export function useStopContext() {
  const guarded = useGuardedStop()

  return useAct(
    (context: string) => guarded(context, (force) => api.downContext(context, force)),
    (_, context) => `The workspaces of ${context} are down`
  )
}
