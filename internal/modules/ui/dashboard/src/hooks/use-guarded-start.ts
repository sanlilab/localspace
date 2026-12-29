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
 * machine's DNS settings, what to do about services that an added one needs, and whether to start although the machine
 * looks short of memory or disk. It runs the request again with each answer, and throws StartDeclined on "Cancel".
 */
export function useApproval() {
  const askDomains = useAskDomains()
  const askNeeds = useAskNeeds()
  const askToStart = useAskToStart()

  return async <T>(call: (allowDomains: boolean, deps: Deps, anyway: boolean) => Promise<T>) => {
    const attempt = async (allowDomains: boolean, deps: Deps, anyway: boolean): Promise<T> => {
      try {
        return await call(allowDomains, deps, anyway)
      } catch (error) {
        if (error instanceof ApiError && error.domains !== undefined && !allowDomains) {
          if (await askDomains(error.domains)) {
            return attempt(true, deps, anyway)
          }

          throw new StartDeclined()
        }

        if (error instanceof ApiError && error.needs !== undefined && deps === "") {
          const choice = await askNeeds(error.needs)
          if (choice !== false) {
            return attempt(allowDomains, choice, anyway)
          }

          throw new StartDeclined()
        }

        if (error instanceof ApiError && error.short !== undefined && !anyway) {
          if (await askToStart(error.short)) {
            return attempt(allowDomains, deps, true)
          }

          throw new StartDeclined()
        }

        throw error
      }
    }

    return attempt(false, "", false)
  }
}

/**
 * useGuardedUp gives lo up for services of a workspace (all of them when none are named), with the questions of
 * useApproval.
 */
export function useGuardedUp() {
  const approve = useApproval()

  return (workspace: string, services: string[] = []) =>
    approve((allowDomains, deps, anyway) => api.up(workspace, services, anyway, allowDomains, deps))
}
