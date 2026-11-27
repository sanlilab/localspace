import { Skeleton } from "skullet/react"

import { useRunText } from "@/features/workspaces/api/runs"
import { sampleLog } from "@/lib/samples"
import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"
import { levelOf, type Line } from "@/components/terminal/log-terminal"
import { LogView } from "@/components/terminal/log-view"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { formatDuration } from "@/utils/time"

export function RunDialog({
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
  const text = useRunText(workspace, unit, run?.id)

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
