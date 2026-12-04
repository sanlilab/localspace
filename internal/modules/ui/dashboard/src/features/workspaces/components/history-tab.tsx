import { HistoryIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import { DataTable, type ColumnSpec } from "@/components/data-table/data-table"
import { useRuns } from "@/features/workspaces/api/runs"
import { sampleRuns } from "@/lib/samples"
import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { EmptyState } from "@/components/empty-state"
import { TableCell, TableRow } from "@/components/ui/table"
import { DeleteAllRuns, RunActions } from "@/features/workspaces/components/run-actions"
import { RunDialog } from "@/features/workspaces/components/run-dialog"
import { stopRowClick } from "@/utils/rows"
import { formatDuration } from "@/utils/time"

const columns: ColumnSpec<c.LogRun>[] = [
  { id: "started", header: "Started", sort: { by: "number", value: (r) => Date.parse(r.startedAt) } },
  {
    id: "duration",
    header: "Ran for",
    sort: { by: "number", value: (r) => Date.parse(r.endedAt) - Date.parse(r.startedAt) },
  },
  { id: "size", header: "Size", sort: { by: "number", value: (r) => r.size } },
]

/**
 * HistoryTab lists the logs a unit's earlier runs left: each start keeps the previous run's log (logs.history in
 * config.yaml, on by default). A run can be read, saved or deleted.
 */
export function HistoryTab({ workspace, unit }: { workspace: string; unit: string }) {
  const runs = useRuns(workspace, unit)
  const [viewing, setViewing] = useState<c.LogRun | null>(null)

  const loading = runs.data === undefined
  const list = runs.data ?? sampleRuns

  if (list.length === 0) {
    return (
      <EmptyState icon={HistoryIcon} title="No earlier runs yet">
        When {unit} starts again, after a crash, a restart or a switch, the log of the run before is kept here.
      </EmptyState>
    )
  }

  return (
    <Skeleton loading={loading} label="Loading earlier runs">
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between px-(--card-spacing)">
          <span className="text-sm text-muted-foreground">
            {list.length} earlier {list.length === 1 ? "run" : "runs"}
          </span>
          <DeleteAllRuns workspace={workspace} unit={unit} />
        </div>
        <DataTable
          data={list}
          columns={columns}
          rowId={(r) => r.id}
          defaultSort={{ id: "started", desc: true }}
          noun="runs"
          actions
          renderRow={(r) => (
            <TableRow
              className="cursor-pointer"
              onClick={() => {
                setViewing(r)
              }}
            >
              <TableCell className="tabular-nums">{new Date(r.startedAt).toLocaleString()}</TableCell>
              <TableCell className="text-muted-foreground tabular-nums">
                {formatDuration(r.startedAt, r.endedAt)}
              </TableCell>
              <TableCell className="text-muted-foreground tabular-nums">{formatBytes(r.size)}</TableCell>
              <TableCell onClick={stopRowClick}>
                <RunActions
                  workspace={workspace}
                  unit={unit}
                  run={r}
                  onRead={() => {
                    setViewing(r)
                  }}
                />
              </TableCell>
            </TableRow>
          )}
        />
        <RunDialog
          workspace={workspace}
          unit={unit}
          run={viewing}
          onClose={() => {
            setViewing(null)
          }}
        />
      </div>
    </Skeleton>
  )
}
