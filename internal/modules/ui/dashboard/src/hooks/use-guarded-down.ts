import { useAskToStop } from "@/components/down-guard"
import { StartDeclined } from "@/hooks/use-guarded-start"
import { ApiError, api } from "@/lib/api-client"

/** inUse is the refusal of a stop that another workspace's running service reads: force overrides it. */
function inUse(error: unknown): error is ApiError {
  return error instanceof ApiError && error.forceable && error.message.includes("is in use")
}

/**
 * useGuardedStop runs a stop of what is called name. When a running service of another workspace reads what it stops,
 * it shows the server's message and throws StartDeclined on "Cancel"; on "Stop anyway" it repeats the stop with force.
 */
export function useGuardedStop() {
  const ask = useAskToStop()

  return async <T>(name: string, stop: (force: boolean) => Promise<T>) => {
    try {
      return await stop(false)
    } catch (error) {
      if (!inUse(error)) {
        throw error
      }

      if (!(await ask({ workspace: name, message: error.message }))) {
        throw new StartDeclined()
      }

      return stop(true)
    }
  }
}

/**
 * useGuardedDown gives lo down for services of a workspace (all of them when none are named), with the question of
 * useGuardedStop.
 */
export function useGuardedDown() {
  const guarded = useGuardedStop()

  return (workspace: string, services: string[] = []) =>
    guarded(workspace, (force) => api.down(workspace, services, force))
}
