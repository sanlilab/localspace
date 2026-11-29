import { HardDriveIcon, MemoryStickIcon } from "lucide-react"

import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { cn } from "@/lib/utils"

/**
 * UsageTotals is what a workspace of a template uses on average: the memory of everything running and the disk of
 * its worktrees and volumes. A measure nothing was recorded for is left out.
 */
export function UsageTotals({ usage, className }: { usage: c.TemplateUsage; className?: string }) {
  const totals = [
    {
      Icon: MemoryStickIcon,
      color: "text-violet-500",
      bytes: usage.memory,
      label: "avg memory",
      title: "Average memory of a workspace with all its services and resources running",
    },
    {
      Icon: HardDriveIcon,
      color: "text-sky-500",
      bytes: usage.disk,
      label: "avg disk",
      title: "Average size of a workspace's worktrees and volumes",
    },
  ]

  return (
    <div className={cn("flex flex-wrap gap-x-3 gap-y-1 text-sm", className)}>
      {totals
        .filter((t) => t.bytes > 0)
        .map(({ Icon, color, bytes, label, title }) => (
          <span key={label} className="flex items-center gap-1.5" title={title}>
            <Icon className={cn("size-4", color)} />
            <span className="font-medium tabular-nums">{formatBytes(bytes)}</span>
            <span className="text-muted-foreground">{label}</span>
          </span>
        ))}
    </div>
  )
}
