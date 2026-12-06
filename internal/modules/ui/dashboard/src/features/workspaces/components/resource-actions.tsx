import { HistoryIcon, RotateCcwIcon, ScrollTextIcon } from "lucide-react"

import type * as c from "@/types/api"
import { RowAction, tone } from "@/components/row-action"
import { UnitCell } from "@/components/unit-cell"

export function ResourceName({ resource: r }: { resource: c.ResourceState }) {
  return (
    <UnitCell
      framework={r.kind}
      remote={r.remote}
      name={r.name}
      details={[r.remote ? r.kind : undefined, r.hostPort === undefined ? undefined : `:${String(r.hostPort)}`]}
    />
  )
}

interface ResourceActionsProps {
  resource: c.ResourceState
  onReset: () => void
  onOpen: (tab: "logs" | "history") => void
}

export function ResourceActions({ resource: r, onReset, onOpen }: ResourceActionsProps) {
  // Only a resource with its own container has logs of its own; a database on a shared server has none, and a volume
  // runs nothing.
  const ownUnit = !r.shared && r.isolation === "instance" && r.kind !== "volume"

  return (
    <div className="flex justify-end gap-1">
      <RowAction
        label={r.kind === "volume" ? `Reset ${r.name}` : `Reset ${r.name} from its seed`}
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
