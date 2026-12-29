import { DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { CopyCommand } from "@/components/updates/copy-command.block"

/** UpdateLost is an update after which no dashboard answers any more. */
export function UpdateLost() {
  return (
    <>
      <DialogHeader>
        <DialogTitle>The dashboard did not start again</DialogTitle>
        <DialogDescription>
          Your workspaces keep running. To open the dashboard, run this in a terminal:
        </DialogDescription>
      </DialogHeader>
      <CopyCommand command="lo ui" />
    </>
  )
}
