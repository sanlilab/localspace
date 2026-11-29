import { HardDriveIcon, MemoryStickIcon } from "lucide-react"

import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { cn } from "@/lib/utils"

/**
 * UsageTotals is what a workspace of a template uses on average: the memory of everything running and the disk of
 * its worktrees and volumes. A measure nothing was recorded for is left out.
 */
export function UsageTotals({ usage, className }: { usage: c.TemplateUsage; className?: string }) {
  return (
    <div className={cn("flex flex-wrap gap-x-3 gap-y-1 text-sm", className)}>
      {usage.memory > 0 && (
        <span
          className="flex items-center gap-1.5"
          title="Average memory of a workspace with all its services and resources running"
        >
          <MemoryStickIcon className="size-4 text-violet-500" />
          <span className="font-medium tabular-nums">{formatBytes(usage.memory)}</span>
          <span className="text-muted-foreground">avg memory</span>
        </span>
      )}
      {usage.disk > 0 && (
        <span className="flex items-center gap-1.5" title="Average size of a workspace's worktrees and volumes">
          <HardDriveIcon className="size-4 text-sky-500" />
          <span className="font-medium tabular-nums">{formatBytes(usage.disk)}</span>
          <span className="text-muted-foreground">avg disk</span>
        </span>
      )}
    </div>
  )
}
