import { SparklesIcon } from "lucide-react"
import { useState } from "react"

import { useWorkspaces } from "@/api/workspaces"
import * as c from "@/types/api"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent } from "@/components/ui/dialog"
import { ReleaseNotes } from "@/components/updates/release-notes.block"
import { UpdateConfirm } from "@/components/updates/update-confirm.block"
import { UpdateFailed } from "@/components/updates/update-failed.block"
import { UpdateLeft } from "@/components/updates/update-left.block"
import { UpdateLost } from "@/components/updates/update-lost.block"
import { UpdateProgress } from "@/components/updates/update-progress.block"
import { useUpdate } from "@/components/updates/update.hook"

/**
 * UpdateContainer is the button in the header while a newer localspace is out, and the dialog that updates to it. While
 * an update runs, the dialog shows on every open page and does not close: the page is about to load again, and what
 * the user would type in it meanwhile would be lost.
 */
export function UpdateContainer() {
  const { update, lost, start } = useUpdate()
  const workspaces = useWorkspaces().data ?? []
  const [open, setOpen] = useState(false)
  const [asking, setAsking] = useState(false)
  const latest = update?.news?.[0]

  if (update === undefined || latest === undefined) {
    return null
  }

  const { error = start.error?.message, notes = [] } = update
  const progress = update.progress ?? (start.isPending ? { step: c.UpdateDownload, percent: 0 } : undefined)
  const begin = () => {
    setAsking(false)
    start.mutate()
  }

  const locked = progress !== undefined && !lost

  const view = () => {
    if (lost) {
      return <UpdateLost />
    }

    if (progress) {
      return <UpdateProgress version={latest.version} progress={progress} />
    }

    if (asking) {
      return (
        <UpdateConfirm
          version={latest.version}
          running={workspaces.filter((w) => w.status === c.StatusUp || w.status === c.StatusPartial).map((w) => w.name)}
          starting={workspaces.filter((w) => w.status === c.StatusStarting).map((w) => w.name)}
          onBack={() => {
            setAsking(false)
          }}
          onAgree={begin}
        />
      )
    }

    if (error !== undefined) {
      return <UpdateFailed current={update.current} error={error} onRetry={begin} />
    }

    if (notes.length > 0) {
      return <UpdateLeft version={latest.version} notes={notes} />
    }

    return (
      <ReleaseNotes
        current={update.current}
        news={update.news ?? []}
        homebrew={update.homebrew === true}
        onUpdate={() => {
          setAsking(true)
        }}
      />
    )
  }

  return (
    <Dialog
      open={open || locked}
      onOpenChange={(next) => {
        if (!locked) {
          setOpen(next)
          setAsking(false)
        }
      }}
    >
      <Button
        variant="secondary"
        size="sm"
        className="rounded-full"
        onClick={() => {
          setOpen(true)
        }}
      >
        <SparklesIcon data-icon="inline-start" className="text-primary" />
        Update<span className="max-sm:sr-only">available</span>
      </Button>
      <DialogContent className="gap-5 sm:max-w-lg" showCloseButton={!locked}>
        {view()}
      </DialogContent>
    </Dialog>
  )
}
