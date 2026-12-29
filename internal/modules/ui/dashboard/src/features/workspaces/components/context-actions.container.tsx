import { PlayIcon, SquareIcon } from "lucide-react"

import { useStartContext } from "@/api/start-context.hook"
import { Button } from "@/components/ui/button"
import { BusyIcon } from "@/components/ui/spinner"
import { useStopContext } from "@/features/workspaces/api/stop-context.hook"
import type * as c from "@/types/api"
import { workspaceActions } from "@/utils/status"

/**
 * ContextActions start and stop the workspaces of a context together, as the buttons of one workspace do: each shows
 * while it changes something, and until it ends.
 */
export function ContextActions({ context, workspaces }: { context: string; workspaces: c.Workspace[] }) {
  const up = useStartContext()
  const down = useStopContext()
  const offers = workspaces.map((w) => workspaceActions(w.status))

  return (
    <div className="ml-auto flex gap-2">
      {(up.isPending || offers.some((o) => o.up)) && (
        <Button
          size="sm"
          variant="outline"
          disabled={up.isPending}
          title={`Start every workspace of ${context}, as lo up --context ${context}`}
          onClick={() => {
            up.mutate(context)
          }}
        >
          <BusyIcon busy={up.isPending} data-icon="inline-start">
            <PlayIcon data-icon="inline-start" />
          </BusyIcon>
          Up all
        </Button>
      )}
      {(down.isPending || offers.some((o) => o.down)) && (
        <Button
          size="sm"
          variant="outline"
          disabled={down.isPending}
          title={`Stop every workspace of ${context}, as lo down --context ${context}`}
          onClick={() => {
            down.mutate(context)
          }}
        >
          <BusyIcon busy={down.isPending} data-icon="inline-start">
            <SquareIcon data-icon="inline-start" />
          </BusyIcon>
          Down all
        </Button>
      )}
    </div>
  )
}
