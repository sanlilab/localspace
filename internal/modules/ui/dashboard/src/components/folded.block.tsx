import { Fragment, type ReactNode } from "react"

import { Badge } from "@/components/ui/badge"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"

/** shown is how many names a cell draws before the rest fold into +K, so a row stays one line high. */
const shown = 2

/** Folded draws the first of a list of names, and the rest as +K with a tooltip that names them. */
export function Folded({ names, children }: { names: string[]; children: (name: string) => ReactNode }) {
  const hidden = names.slice(shown)

  return (
    <div className="flex flex-wrap items-center gap-1">
      {names.slice(0, shown).map((name) => (
        <Fragment key={name}>{children(name)}</Fragment>
      ))}
      {hidden.length > 0 && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="secondary">+{hidden.length}</Badge>
          </TooltipTrigger>
          <TooltipContent>{hidden.join(", ")}</TooltipContent>
        </Tooltip>
      )}
    </div>
  )
}
