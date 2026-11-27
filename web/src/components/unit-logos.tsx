import type { ReactNode } from "react"

import { UnitAvatar } from "@/components/framework-logo"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"

/** UnitLogo is one service or resource in a row of logos: its framework or kind, and its status when it has one. */
export interface UnitLogo {
  key: string
  /** label names it in the tooltip. */
  label: string
  framework: string | undefined
  run?: string
  status?: string
}

/**
 * UnitLogos is the cell that lists services or resources wherever a table does: each one's logo in the same square,
 * a status dot when it runs somewhere, a tooltip naming it, and a count after them.
 */
export function UnitLogos({ items, count }: { items: UnitLogo[]; count: ReactNode }) {
  return (
    <div className="flex items-center gap-1">
      {items.map((i) => (
        <Tooltip key={i.key}>
          <TooltipTrigger asChild>
            <UnitAvatar framework={i.framework} run={i.run} status={i.status} />
          </TooltipTrigger>
          <TooltipContent>{i.label}</TooltipContent>
        </Tooltip>
      ))}
      <span className="ml-1 text-xs text-muted-foreground tabular-nums">{count}</span>
    </div>
  )
}
