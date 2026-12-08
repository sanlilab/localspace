import * as c from "@/types/api"

/** moving reports whether a unit is on its way between states, which lo is moving it through from any process. */
export function moving(status: string) {
  return status === c.UnitStarting || status === c.UnitStopping || status === c.UnitRestarting
}

/**
 * workspaceActions says which of lo up, lo down and lo restart change a workspace in status, so a page offers only
 * those: a workspace that is down has nothing to stop, and one that is up has nothing left to start. A broken
 * workspace gets up and down, because its status does not say what still runs.
 */
export function workspaceActions(status: string) {
  const runs = status === c.StatusUp || status === c.StatusPartial
  const rests = status === c.StatusCreated || status === c.StatusDown || status === c.StatusPartial
  const unknown = status === c.StatusBroken

  return {
    up: rests || unknown,
    // A start that hangs, from here or from the CLI, is stopped with down.
    down: runs || unknown || status === c.StatusStarting,
    restart: runs,
  }
}
