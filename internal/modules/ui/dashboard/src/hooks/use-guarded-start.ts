import { useFetchNeed } from "@/api/need"
import { useAskToStart } from "@/components/start-guard"
import { api } from "@/lib/api-client"

/** StartDeclined is the user answering "Cancel" to the warning before a start: nothing started and nothing failed. */
export class StartDeclined extends Error {
  constructor() {
    super("start cancelled")
    this.name = "StartDeclined"
  }
}

/**
 * useGuardedUp gives lo up for services of a workspace (all of them when none are named), checking what starting them
 * takes first. When the machine looks short it asks the user and throws StartDeclined on "Cancel"; otherwise it starts,
 * with anyway set when the user said to start regardless.
 */
export function useGuardedUp() {
  const fetchNeed = useFetchNeed()
  const ask = useAskToStart()

  return async (workspace: string, services: string[] = []) => {
    const need = await fetchNeed(workspace, services)
    if (need.short && !(await ask(need))) {
      throw new StartDeclined()
    }

    return api.up(workspace, services, need.short)
  }
}
