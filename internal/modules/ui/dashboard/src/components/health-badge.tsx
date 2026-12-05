import { toneClass } from "@/components/tone-tag"
import { Badge } from "@/components/ui/badge"
import * as c from "@/types/api"
import { cn } from "cn"

/**
 * HealthBadge shows what the checks of a running service found, with the reason of the last failure as its tooltip, and
 * how often lo started the service again by itself. It shows nothing for a service that has neither.
 */
export function HealthBadge({
  health,
  reason,
  restarts = 0,
  className,
}: {
  health?: string
  reason?: string
  restarts?: number
  className?: string
}) {
  if (!health && restarts === 0) {
    return null
  }

  return (
    <>
      {health && (
        <Badge
          variant="outline"
          className={cn(health === c.HealthUnhealthy ? toneClass.bad : toneClass.ok, className)}
          title={reason}
        >
          {health}
        </Badge>
      )}
      {restarts > 0 && (
        <span className="text-xs whitespace-nowrap text-muted-foreground" title="Times lo started it again by itself">
          restarted {restarts}×
        </span>
      )}
    </>
  )
}
