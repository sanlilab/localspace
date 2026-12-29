import { CircleCheckIcon, CircleXIcon, RotateCwIcon, TriangleAlertIcon, type LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

import { signalText, type Signal } from "@/components/tone-tag"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"

/** shown is how many workspaces are named before the rest is a number. */
const shown = 3

interface UpdateConfirmProps {
  version: string
  /** running and starting are the names of the workspaces that run and that are on their way up. */
  running: string[]
  starting: string[]
  onBack: () => void
  onAgree: () => void
}

/** UpdateConfirm says what an update stops for a moment and what it leaves running, before it starts. */
export function UpdateConfirm({ version, running, starting, onBack, onAgree }: UpdateConfirmProps) {
  return (
    <>
      <DialogHeader>
        <DialogTitle>Update to {version}?</DialogTitle>
        <DialogDescription>This page closes for a few seconds, then opens again by itself.</DialogDescription>
      </DialogHeader>
      <ul className="flex flex-col divide-y rounded-lg border">
        <Effect icon={CircleCheckIcon} signal="ok" title="Keeps running">
          {running.length === 0 ? "No workspace runs now." : `${names(running)}, with their services and data.`}
        </Effect>
        <Effect icon={RotateCwIcon} signal="amber" title="Stops, then starts again">
          The dashboard, and the part of localspace that restarts crashed services.
        </Effect>
        <Effect icon={CircleXIcon} signal="bad" title="Closes">
          Terminals that you opened in the dashboard. What you run in them stops.
        </Effect>
      </ul>
      {starting.length > 0 && (
        <Alert>
          <TriangleAlertIcon className={signalText.amber} />
          <AlertDescription>
            {names(starting)} {starting.length === 1 ? "is" : "are"} still starting. Wait until then, or the update can
            stop the start halfway.
          </AlertDescription>
        </Alert>
      )}
      <DialogFooter>
        <Button variant="outline" onClick={onBack}>
          Back
        </Button>
        <Button onClick={onAgree}>{starting.length > 0 ? "Update anyway" : "Update"}</Button>
      </DialogFooter>
    </>
  )
}

interface EffectProps {
  icon: LucideIcon
  signal: Signal
  title: string
  children: ReactNode
}

function Effect({ icon: Icon, signal, title, children }: EffectProps) {
  return (
    <li className="flex items-start gap-3 p-3 text-sm">
      <Icon className={`mt-0.5 size-4 shrink-0 ${signalText[signal]}`} />
      <span>
        <span className="block font-medium">{title}</span>
        <span className="text-muted-foreground">{children}</span>
      </span>
    </li>
  )
}

/** names lists the first workspaces by name and counts the rest: "shop-a, shop-b, shop-c and 12 more". */
function names(all: string[]) {
  const more = all.length - shown

  return more > 0 ? `${all.slice(0, shown).join(", ")} and ${String(more)} more` : all.join(", ")
}
