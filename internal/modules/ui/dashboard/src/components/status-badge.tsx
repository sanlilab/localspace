import { toneClass, signalDot, type Signal } from "@/components/tone-tag"
import { Badge } from "@/components/ui/badge"
import { BusyIcon } from "@/components/ui/spinner"
import * as c from "@/types/api"
import { cn } from "cn"

/** signals is what a status means: well, on its way, or in trouble; any other status is at rest. */
const signals: Partial<Record<string, Signal>> = {
  [c.StatusUp]: "ok",
  [c.UnitRunning]: "ok",
  // A oneshot that ran to completion.
  [c.UnitDone]: "ok",
  // Resources report ready once they take connections.
  ready: "ok",
  [c.StatusStarting]: "amber",
  [c.UnitStopping]: "amber",
  [c.UnitRestarting]: "amber",
  [c.StatusPartial]: "amber",
  [c.StatusBroken]: "bad",
  [c.UnitFailed]: "bad",
  [c.UnitMissing]: "bad",
  [c.UnitReachable]: "ok",
  [c.UnitUnreachable]: "bad",
  [c.UnitUnresolved]: "bad",
}

/**
 * StatusBadge shows a workspace's, unit's or resource's status in its tone: green runs, amber moves, red fails. A
 * settled status has a dot; a moving one shows the logo's spinner instead (and its beat once it settles).
 */
export function StatusBadge({ status }: { status: string }) {
  const signal = signals[status]

  return (
    <Badge variant="outline" className={signal === undefined ? "text-muted-foreground" : toneClass[signal]}>
      <BusyIcon busy={signal === "amber"}>
        <span
          className={cn("size-1.5 rounded-full", signal === undefined ? "bg-muted-foreground/50" : signalDot[signal])}
        />
      </BusyIcon>
      {status || "unknown"}
    </Badge>
  )
}
