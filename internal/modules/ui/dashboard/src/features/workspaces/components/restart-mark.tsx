import { RotateCwIcon } from "lucide-react"

import { toneClass } from "@/components/tone-tag"
import { Badge } from "@/components/ui/badge"
import { BusyIcon } from "@/components/ui/spinner"
import { useServiceActions } from "@/features/workspaces/api/services"
import type * as c from "@/types/api"
import { moving } from "@/utils/status"
import { cn } from "cn"

/** restartParts are the external parts a running service reads that now resolve to another source than when it started. */
export function restartParts(service: c.ServiceState) {
  return service.restartFor ?? []
}

/**
 * RestartMark says a running service reads external parts that now resolve elsewhere, and restarts it on a click: the
 * restart gives it the new source. It shows nothing for a service that is up to date.
 */
export function RestartMark({
  workspace,
  service,
  className,
}: {
  workspace: string
  service: c.ServiceState
  className?: string
}) {
  const { restart } = useServiceActions(workspace, service.name)
  const parts = restartParts(service)

  if (parts.length === 0) {
    return null
  }

  return (
    <Badge asChild variant="outline" className={cn(toneClass.amber, "cursor-pointer hover:bg-amber-100", className)}>
      <button
        type="button"
        title={`${service.name} reads ${parts.join(", ")} from a source that changed since it started. Click to restart it.`}
        disabled={restart.isPending || moving(service.status)}
        onClick={(e) => {
          e.stopPropagation()
          restart.mutate()
        }}
      >
        <BusyIcon busy={restart.isPending}>
          <RotateCwIcon />
        </BusyIcon>
        restart required: {parts.join(", ")}
      </button>
    </Badge>
  )
}
