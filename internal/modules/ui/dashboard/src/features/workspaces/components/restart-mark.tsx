import { RotateCwIcon } from "lucide-react"

import { toneClass } from "@/components/tone-tag"
import { Badge } from "@/components/ui/badge"
import { BusyIcon } from "@/components/ui/spinner"
import { useServiceActions } from "@/features/workspaces/api/services"
import type * as c from "@/types/api"
import { moving } from "@/utils/status"
import { cn } from "cn"

/** changedFields are the fields of a running service that have another value now than when it started. */
export function changedFields(service: c.ServiceState) {
  return (service.changes ?? []).map((ch) => ch.field)
}

/**
 * RestartMark says a running service started with other values than its template gives it now, and restarts it on a
 * click: the restart gives it the new ones. It shows nothing for a service that is up to date.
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
  const fields = changedFields(service)

  if (fields.length === 0) {
    return null
  }

  return (
    <Badge asChild variant="outline" className={cn(toneClass.amber, "cursor-pointer hover:bg-amber-100", className)}>
      <button
        type="button"
        title={`${service.name} started with other values for ${fields.join(", ")}. Click to restart it.`}
        disabled={restart.isPending || moving(service.status)}
        onClick={(e) => {
          e.stopPropagation()
          restart.mutate()
        }}
      >
        <BusyIcon busy={restart.isPending}>
          <RotateCwIcon />
        </BusyIcon>
        restart required: {fields.join(", ")}
      </button>
    </Badge>
  )
}
