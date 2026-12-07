import { useAskToStop } from "@/components/down-guard"
import { StartDeclined } from "@/hooks/use-guarded-start"
import { ApiError, api } from "@/lib/api-client"

/** inUse is the refusal of a stop that another workspace's running service reads: force overrides it. */
function inUse(error: unknown): error is ApiError {
  return error instanceof ApiError && error.forceable && error.message.includes("is in use")
}

/**
 * useGuardedDown gives lo down for services of a workspace (all of them when none are named). When a running service
 * of another workspace reads what it stops, it shows the server's message and throws StartDeclined on "Cancel"; on
 * "Stop anyway" it repeats the stop with force.
 */
export function useGuardedDown() {
  const ask = useAskToStop()

  return async (workspace: string, services: string[] = []) => {
    try {
      return await api.down(workspace, services)
    } catch (error) {
      if (!inUse(error)) {
        throw error
      }

      if (!(await ask({ workspace, message: error.message }))) {
        throw new StartDeclined()
      }

      return api.down(workspace, services, true)
    }
  }
}
