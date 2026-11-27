import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { DownloadIcon, EyeIcon, HistoryIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/lib/api-client"
import { sampleLog, sampleRuns } from "@/lib/samples"
import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { Confirm } from "@/components/confirm-dialog"
import { levelOf, type Line } from "@/components/terminal/log-terminal"
import { LogView } from "@/components/terminal/log-view"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { formatDuration } from "@/utils/time"

/**
 * HistoryTab lists the logs a unit's earlier runs left: each start keeps the previous run's log (logs.history in
 * config.yaml, on by default). A run can be read, saved or deleted.
 */
export function HistoryTab({ workspace, unit }: { workspace: string; unit: string }) {
  const runs = useQuery({
    queryKey: keys.runs(workspace, unit),
    queryFn: () => api.runs(workspace, unit),
  })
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

function DeleteAllRuns({ workspace, unit }: { workspace: string; unit: string }) {
  const client = useQueryClient()

  return (
    <Confirm
      title={`Delete every earlier run of ${unit}?`}
      description="Their logs are deleted for good; the current run is not touched."
      action="Delete all"
      run={async () => {
        const r = await api.removeRuns(workspace, unit)
        await client.invalidateQueries({
          queryKey: keys.runs(workspace, unit),
        })

        return `${String(r.removed)} runs deleted`
      }}
      trigger={
        <Button variant="outline" size="sm">
          <Trash2Icon data-icon="inline-start" className="text-red-600" />
          Delete all
        </Button>
      }
    />
  )
}

interface RunActionsProps {
  workspace: string
  unit: string
  run: c.LogRun
  onRead: () => void
}

function RunActions({ workspace, unit, run, onRead }: RunActionsProps) {
  const client = useQueryClient()
  const remove = useMutation({
    mutationFn: () => api.removeRuns(workspace, unit, run.id),
    onSuccess: () => {
      toast.success("Run deleted")
    },
    onError: (error) => {
      toast.error(error.message)
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.runs(workspace, unit) })
    },
  })

  return (
    <div className="flex justify-end gap-1">
      <Button variant="ghost" size="icon-sm" aria-label="Read" className="text-sky-600" onClick={onRead}>
        <EyeIcon />
      </Button>
      <Button variant="ghost" size="icon-sm" aria-label="Save" className="text-violet-600" asChild>
        <a href={api.runURL(workspace, unit, run.id)} download>
          <DownloadIcon />
        </a>
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Delete"
        className="text-red-600"
        disabled={remove.isPending}
        onClick={() => {
          remove.mutate()
        }}
      >
        <Trash2Icon />
      </Button>
    </div>
  )
}

function RunDialog({
  workspace,
  unit,
  run,
  onClose,
}: {
  workspace: string
  unit: string
  run: c.LogRun | null
  onClose: () => void
}) {
  const text = useQuery({
    queryKey: [...keys.runs(workspace, unit), run?.id],
    queryFn: () => api.runText(workspace, unit, run?.id ?? ""),
    enabled: run !== null,
  })

  return (
    <Dialog
      open={run !== null}
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-5xl">
        <DialogHeader>
          <DialogTitle>
            {unit}, run of {run ? new Date(run.startedAt).toLocaleString() : ""}
          </DialogTitle>
          <DialogDescription>
            {run ? `Ran for ${formatDuration(run.startedAt, run.endedAt)} · ${formatBytes(run.size)}` : ""}
          </DialogDescription>
        </DialogHeader>
        <Skeleton data={text.data} sample={sampleLog} label="Loading the run's log">
          {(log) => <LogView lines={toLines(unit, log)} showUnit={false} empty="The run wrote nothing." />}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}

/** toLines splits an archived run into the lines LogView shows. */
function toLines(unit: string, text: string): Line[] {
  return text
    .split("\n")
    .filter((line, i, all) => line !== "" || i < all.length - 1)
    .map((line, id) => ({ id, unit, text: line, level: levelOf(line) }))
}
