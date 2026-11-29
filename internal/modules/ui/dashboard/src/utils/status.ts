import * as c from "@/types/api"

/** moving reports whether a unit is on its way between states, which lo is moving it through from any process. */
export function moving(status: string) {
  return status === c.UnitStarting || status === c.UnitStopping || status === c.UnitRestarting
}
