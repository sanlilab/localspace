import { DownloadIcon, EyeIcon, Trash2Icon } from "lucide-react"
import { toast } from "sonner"

import { runURL, useRemoveRuns } from "@/features/workspaces/api/runs"
import type * as c from "@/types/api"
import { Confirm } from "@/components/confirm-dialog"
import { Button } from "@/components/ui/button"

export function DeleteAllRuns({ workspace, unit }: { workspace: string; unit: string }) {
  const remove = useRemoveRuns(workspace, unit)

  return (
    <Confirm
      title={`Delete every earlier run of ${unit}?`}
      description="Their logs are deleted for good; the current run is not touched."
      action="Delete all"
      run={async () => {
        const r = await remove.mutateAsync(null)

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

export function RunActions({ workspace, unit, run, onRead }: RunActionsProps) {
  const remove = useRemoveRuns(workspace, unit)

  return (
    <div className="flex justify-end gap-1">
      <Button variant="ghost" size="icon-sm" aria-label="Read" className="text-sky-600" onClick={onRead}>
        <EyeIcon />
      </Button>
      <Button variant="ghost" size="icon-sm" aria-label="Save" className="text-violet-600" asChild>
        <a href={runURL(workspace, unit, run.id)} download>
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
          remove.mutate(run.id, {
            onSuccess: () => {
              toast.success("Run deleted")
            },
            onError: (error) => {
              toast.error(error.message)
            },
          })
        }}
      >
        <Trash2Icon />
      </Button>
    </div>
  )
}
