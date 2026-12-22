import { useFetchNeed } from "@/api/need"
import { useAskDomains } from "@/components/domains-guard"
import { useAskNeeds } from "@/components/needs-guard"
import { useAskToStart } from "@/components/start-guard"
import { ApiError, api } from "@/lib/api-client"
import type { Deps } from "@/types/api"

/** StartDeclined is the user answering "Cancel" to the warning before a start: nothing started and nothing failed. */
export class StartDeclined extends Error {
  constructor() {
    super("start cancelled")
    this.name = "StartDeclined"
  }
}

/**
 * useApproval runs a request that lo may refuse with a question for the user: whether a template's domains join this
 * machine's DNS settings, and what to do about services that an added one needs. It runs the request again with each
 * answer, and throws StartDeclined on "Cancel".
 */
export function useApproval() {
  const askDomains = useAskDomains()
  const askNeeds = useAskNeeds()

  return async <T>(call: (allowDomains: boolean, deps: Deps) => Promise<T>) => {
    const attempt = async (allowDomains: boolean, deps: Deps): Promise<T> => {
      try {
        return await call(allowDomains, deps)
      } catch (error) {
        if (error instanceof ApiError && error.domains !== undefined && !allowDomains) {
          if (await askDomains(error.domains)) {
            return attempt(true, deps)
          }

          throw new StartDeclined()
        }

        if (error instanceof ApiError && error.needs !== undefined && deps === "") {
          const choice = await askNeeds(error.needs)
          if (choice !== false) {
            return attempt(allowDomains, choice)
          }

          throw new StartDeclined()
        }

        throw error
      }
    }

    return attempt(false, "")
  }
}

/**
 * useGuardedUp gives lo up for services of a workspace (all of them when none are named), checking what starting them
 * takes first. When the machine looks short it asks the user and throws StartDeclined on "Cancel"; otherwise it starts,
 * with anyway set when the user said to start regardless. A template's domains this machine does not answer,
 * and services that an added one needs, are asked about too.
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

    return approve((allowDomains, deps) => api.up(workspace, services, need.short, allowDomains, deps))
  }
}
