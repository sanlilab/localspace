import { CirclePauseIcon, FilterXIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"

interface FlowEmptyProps {
  /** stopped says that only stopped units are left out: without Only running there is something to draw. */
  stopped: boolean
  onShowStopped: () => void
  onReset: () => void
}

/** FlowEmpty says why the filters leave nothing to draw, with the way out of it. */
export function FlowEmpty({ stopped, onShowStopped, onReset }: FlowEmptyProps) {
  return (
    <Empty className="h-full">
      <EmptyHeader>
        <EmptyMedia variant="icon">{stopped ? <CirclePauseIcon /> : <FilterXIcon />}</EmptyMedia>
        <EmptyTitle>{stopped ? "Nothing is running" : "The filters leave out everything"}</EmptyTitle>
        <EmptyDescription>
          {stopped
            ? "The page shows only what is running. Start a workspace, or turn off Only running to see what is stopped."
            : "Turn on more in the panel, or reset the filters."}
        </EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Button variant="outline" size="sm" onClick={stopped ? onShowStopped : onReset}>
          {stopped ? "Show what is stopped" : "Reset the filters"}
        </Button>
      </EmptyContent>
    </Empty>
  )
}
