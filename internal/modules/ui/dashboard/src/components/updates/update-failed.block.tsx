import { Button } from "@/components/ui/button"
import { DialogClose, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"

interface UpdateFailedProps {
  current: string
  error: string
  onRetry: () => void
}

/** UpdateFailed says why an update did not work; the localspace that ran before still does. */
export function UpdateFailed({ current, error, onRetry }: UpdateFailedProps) {
  return (
    <>
      <DialogHeader>
        <DialogTitle>The update did not work</DialogTitle>
        <DialogDescription>Nothing changed: you still have {current}, and it keeps running.</DialogDescription>
      </DialogHeader>
      <p className="max-h-40 overflow-y-auto rounded-lg border bg-muted/40 p-3 text-sm break-words">{error}</p>
      <DialogFooter>
        <DialogClose asChild>
          <Button variant="outline">Close</Button>
        </DialogClose>
        <Button onClick={onRetry}>Try again</Button>
      </DialogFooter>
    </>
  )
}
