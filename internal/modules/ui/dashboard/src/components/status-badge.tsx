import { Badge } from "@/components/ui/badge"
import { BusyIcon } from "@/components/ui/spinner"
import * as c from "@/types/api"
import { cn } from "@/lib/utils"

/** Tone is what a status means: working, on its way, in trouble, or at rest. */
type Tone = "ok" | "busy" | "bad" | "idle"

const tones: Record<string, Tone> = {
  [c.StatusUp]: "ok",
  [c.UnitRunning]: "ok",
  // Resources report ready once they take connections.
  ready: "ok",
  [c.StatusStarting]: "busy",
  [c.UnitStopping]: "busy",
  [c.UnitRestarting]: "busy",
  [c.StatusPartial]: "busy",
  [c.StatusBroken]: "bad",
  [c.UnitFailed]: "bad",
  [c.UnitMissing]: "bad",
}

/** dot marks a settled status; a busy one shows the logo's spinner instead (and its beat once it settles). */
const toneClass: Record<Tone, { badge: string; dot?: string }> = {
  ok: {
    badge: "border-emerald-600/30 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400",
    dot: "bg-emerald-500",
  },
  busy: {
    badge: "border-amber-600/30 bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-400",
  },
  bad: {
    badge: "border-red-600/30 bg-red-50 text-red-700 dark:bg-red-950/40 dark:text-red-400",
    dot: "bg-red-500",
  },
  idle: { badge: "text-muted-foreground", dot: "bg-muted-foreground/50" },
}

/** StatusBadge shows a workspace's, unit's or resource's status in its tone: green runs, amber moves, red fails. */
export function StatusBadge({ status }: { status: string }) {
  const name = tones[status] ?? "idle"
  const tone = toneClass[name]

  return (
    <Badge variant="outline" className={tone.badge}>
      <BusyIcon busy={name === "busy"}>
        <span className={cn("size-1.5 rounded-full", tone.dot)} />
      </BusyIcon>
      {status || "unknown"}
    </Badge>
  )
}
