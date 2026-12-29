import { TriangleAlertIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"

/** FlowProblem stands in for a graph that the page could not read or draw. */
export function FlowProblem({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <Empty className="h-full" role="alert">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <TriangleAlertIcon />
        </EmptyMedia>
        <EmptyTitle>Could not draw the graph</EmptyTitle>
        <EmptyDescription className="font-mono text-xs">
          {error instanceof Error ? error.message : String(error)}
        </EmptyDescription>
        <EmptyDescription>
          If the graph is large, select fewer workspaces. The command <code>lo graph</code> prints the same references.
        </EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Button variant="outline" size="sm" onClick={onRetry}>
          Try again
        </Button>
      </EmptyContent>
    </Empty>
  )
}
