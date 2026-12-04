import { useFetchNeed } from "@/api/need"
import { useAskDomains } from "@/components/domains-guard"
import { useAskToStart } from "@/components/start-guard"
import { ApiError, api } from "@/lib/api-client"

/** StartDeclined is the user answering "Cancel" to the warning before a start: nothing started and nothing failed. */
export class StartDeclined extends Error {
  constructor() {
    super("start cancelled")
    this.name = "StartDeclined"
  }
}

/**
 * useApproval runs a request that a template with domains this machine does not answer refuses: it asks the user, who
 * must agree before the template changes how names resolve here, and runs the request again with allowDomains. It
 * throws StartDeclined on "Cancel".
 */
export function useApproval() {
  const ask = useAskDomains()

  return async <T>(call: (allowDomains: boolean) => Promise<T>) => {
    try {
      return await call(false)
    } catch (error) {
      if (!(error instanceof ApiError) || error.domains === undefined) {
        throw error
      }

      if (!(await ask(error.domains))) {
        throw new StartDeclined()
      }

      return call(true)
    }
  }
}

/**
 * useGuardedUp gives lo up for services of a workspace (all of them when none are named), checking what starting them
 * takes first. When the machine looks short it asks the user and throws StartDeclined on "Cancel"; otherwise it starts,
 * with anyway set when the user said to start regardless. A template's domains this machine does not answer are asked
 * about too.
 */
export function useGuardedUp() {
  const fetchNeed = useFetchNeed()
  const ask = useAskToStart()
  const approve = useApproval()

  return async (workspace: string, services: string[] = []) => {
    const need = await fetchNeed(workspace, services)
    if (need.short && !(await ask(need))) {
      throw new StartDeclined()
    }

    return approve((allowDomains) => api.up(workspace, services, need.short, allowDomains))
  }
}
