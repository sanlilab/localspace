import type { ReactNode } from "react"

import { ServiceLogo, frameworkLabel, remoteLogo } from "@/components/framework-logo"
import { remoteLabel } from "@/components/remote"
import type * as c from "@/types/api"
import { cn } from "cn"

interface UnitCellProps {
  /** framework is a discovered framework or a resource kind; run says how a service runs, and a resource has none. */
  framework: string | undefined
  run?: string
  /** remote is set for a unit that runs elsewhere: it gets a cloud, and its line says where. */
  remote?: c.RemoteUnit
  /** name is the unit's name, or a link to its page. */
  name: ReactNode
  /** details follow what it is built with in the line under the name, such as its port; empty ones are left out. */
  details?: (string | undefined)[]
  /** title is the tooltip of the line under the name. */
  title?: string
  /** truncate cuts a name or line that does not fit, in a table whose columns have a fixed width. */
  truncate?: boolean
  /** detailClassName sizes the line under the name. */
  detailClassName?: string
}

/** UnitCell is the cell that names a service or resource wherever a table does: its logo, its name, and what it is. */
export function UnitCell({
  framework,
  run,
  remote,
  name,
  details,
  title,
  truncate = false,
  detailClassName,
}: UnitCellProps) {
  return (
    <div className="flex items-center gap-2.5">
      <ServiceLogo framework={remote ? remoteLogo : framework} run={run} />
      <div className="min-w-0">
        <div className={cn("font-medium", truncate && "truncate")}>{name}</div>
        <div className={cn("text-xs text-muted-foreground", truncate && "truncate", detailClassName)} title={title}>
          {[remote ? remoteLabel(remote) : frameworkLabel(framework, run), ...(details ?? []).filter(Boolean)].join(
            " · "
          )}
        </div>
      </div>
    </div>
  )
}
