import { HistoryIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import { useRuns } from "@/features/workspaces/api/runs"
import { sampleRuns } from "@/lib/samples"
import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { DeleteAllRuns, RunActions } from "@/features/workspaces/components/run-actions"
import { RunDialog } from "@/features/workspaces/components/run-dialog"
import { formatDuration } from "@/utils/time"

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
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <HistoryIcon />
          </EmptyMedia>
          <EmptyTitle>No earlier runs yet</EmptyTitle>
          <EmptyDescription>
            When {unit} starts again, after a crash, a restart or a switch, the log of the run before is kept here.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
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
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Started</TableHead>
              <TableHead>Ran for</TableHead>
              <TableHead>Size</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((r) => (
              <TableRow
                key={r.id}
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
                <TableCell
                  onClick={(e) => {
                    e.stopPropagation()
                  }}
                >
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
            ))}
          </TableBody>
        </Table>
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
