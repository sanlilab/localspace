import * as c from "@/types/api"
import { DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Progress } from "@/components/ui/progress"

const steps: Partial<Record<c.UpdateStep, string>> = {
  [c.UpdateDownload]: "Downloading",
  [c.UpdateCheck]: "Checking the download",
  [c.UpdateInstall]: "Installing",
  [c.UpdatePlugins]: "Updating the plugins",
  [c.UpdateRestart]: "Restarting the dashboard",
}

/** UpdateProgress shows how far the update to version is. */
export function UpdateProgress({ version, progress }: { version: string; progress: c.UpdateProgress }) {
  return (
    <>
      <DialogHeader>
        <DialogTitle>Updating to {version}</DialogTitle>
        <DialogDescription>This page opens again by itself when it is done.</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-2 pb-2">
        <div className="flex items-baseline justify-between text-sm">
          <span aria-live="polite">{steps[progress.step] ?? "Updating"}</span>
          <span className="font-medium tabular-nums">{progress.percent}%</span>
        </div>
        <Progress value={progress.percent} aria-label={`Update to ${version}`} />
      </div>
    </>
  )
}
