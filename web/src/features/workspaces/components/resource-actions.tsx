import { HistoryIcon, RotateCcwIcon, ScrollTextIcon } from "lucide-react"

import type * as c from "@/types/api"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { RowAction, tone } from "@/components/row-action"

export function ResourceName({ resource: r }: { resource: c.ResourceState }) {
  return (
    <div className="flex items-center gap-2.5">
      <FrameworkLogo framework={r.kind} />
      <div className="min-w-0">
        <div className="font-medium">{r.name}</div>
        <div className="text-xs text-muted-foreground">
          {frameworkLabel(r.kind)}
          {r.hostPort === undefined ? "" : ` · :${String(r.hostPort)}`}
        </div>
      </div>
    </div>
  )
}

interface ResourceActionsProps {
  resource: c.ResourceState
  onReset: () => void
  onOpen: (tab: "logs" | "history") => void
}

export function ResourceActions({ resource: r, onReset, onOpen }: ResourceActionsProps) {
  // Only a resource with its own container has logs of its own; a database on a shared server has none.
  const ownUnit = !r.shared && r.isolation === "instance"

  return (
    <div className="flex justify-end gap-1">
      <RowAction
        label={`Reset ${r.name} from its seed`}
        tone={tone.reset}
        disabled={Boolean(r.shared)}
        onClick={onReset}
      >
        <RotateCcwIcon />
      </RowAction>
      {ownUnit && (
        <>
          <RowAction
            label={`Logs of ${r.name}`}
            tone={tone.logs}
            onClick={() => {
              onOpen("logs")
            }}
          >
            <ScrollTextIcon />
          </RowAction>
          <RowAction
            label={`Earlier runs of ${r.name}`}
            tone={tone.history}
            onClick={() => {
              onOpen("history")
            }}
          >
            <HistoryIcon />
          </RowAction>
        </>
      )}
    </div>
  )
}
