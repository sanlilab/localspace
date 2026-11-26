import { Badge } from "@/components/ui/badge"
import * as c from "@/api/contract"

type Variant = "default" | "secondary" | "destructive" | "outline"

const variants: Record<string, Variant> = {
  [c.StatusUp]: "default",
  [c.UnitRunning]: "default",
  [c.StatusStarting]: "secondary",
  [c.StatusPartial]: "secondary",
  [c.StatusBroken]: "destructive",
  [c.UnitFailed]: "destructive",
}

/** StatusBadge shows a workspace's, unit's or resource's status: running is solid, trouble is red. */
export function StatusBadge({ status }: { status: string }) {
  return (
    <Badge variant={variants[status] ?? "outline"}>{status || "unknown"}</Badge>
  )
}
