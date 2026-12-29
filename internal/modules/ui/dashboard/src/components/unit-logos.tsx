import type { ReactNode } from "react"

import { StatusDot, UnitAvatar, statusSignal } from "@/components/framework-logo"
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

/** shown is how many logos a row draws before the rest fold into +K, so a cell is as wide with 3 units as with 30. */
const shown = 4

/** troubleRank is how much each signal needs attention; a status without a color ranks between starting and healthy. */
const troubleRank = { ok: 0, bad: 3, amber: 2 }

/** trouble ranks a status by how much it needs attention: failed or exited first, then starting, then any other not running. */
function trouble(status: string | undefined) {
  if (status === undefined) {
    return 0
  }

  const signal = statusSignal(status)

  return signal === undefined ? 1 : troubleRank[signal]
}

/**
 * UnitLogos is the cell that lists services or resources wherever a table does: each one's logo in the same square,
 * a status dot when it runs somewhere, a tooltip naming it, and a count after them. Past a few logos the rest fold
 * into +K, whose tooltip names them; units that are not running come first, so a problem is never folded away while
 * a healthy unit shows, and +K carries the dot of the worst unit it hides. A cell with nothing to list shows a dash.
 */
export function UnitLogos({ items, count }: { items: UnitLogo[]; count: ReactNode }) {
  // A row that fits keeps its order; one that folds puts trouble first. toSorted is stable, so units keep their
  // order within a rank.
  const folds = items.length > shown
  const ordered = folds ? items.toSorted((a, b) => trouble(b.status) - trouble(a.status)) : items
  const hidden = folds ? ordered.slice(shown - 1) : []
  const visible = folds ? ordered.slice(0, shown - 1) : ordered
  // The hidden units are in order of trouble, so the first is the worst.
  const worst = hidden[0]

  if (items.length === 0) {
    return <span className="text-muted-foreground">–</span>
  }

  return (
    <div className="flex w-48 items-center gap-1">
      {visible.map((i) => (
        <Tooltip key={i.key}>
          <TooltipTrigger asChild>
            <UnitAvatar framework={i.framework} run={i.run} status={i.status} />
          </TooltipTrigger>
          <TooltipContent>{i.label}</TooltipContent>
        </Tooltip>
      ))}
      {hidden.length > 0 && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="relative inline-grid size-7 shrink-0 place-items-center rounded-full bg-muted text-xs font-medium text-muted-foreground tabular-nums">
              +{hidden.length}
              {worst.status !== undefined && trouble(worst.status) > 0 && (
                <StatusDot status={worst.status} className="right-0 bottom-0" />
              )}
            </span>
          </TooltipTrigger>
          <TooltipContent className="flex-col items-start gap-1">
            {hidden.map((i) => (
              <span key={i.key} className="flex items-center gap-2">
                <UnitAvatar
                  framework={i.framework}
                  run={i.run}
                  status={i.status}
                  className="size-6 rounded bg-background text-foreground"
                />
                {i.label}
              </span>
            ))}
          </TooltipContent>
        </Tooltip>
      )}
      <span className="ml-1 text-xs text-muted-foreground tabular-nums">{count}</span>
    </div>
  )
}
