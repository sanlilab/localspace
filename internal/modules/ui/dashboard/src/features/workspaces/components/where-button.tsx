import { CloudIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { SetDialog } from "@/features/workspaces/components/set-dialog"
import type * as c from "@/types/api"

/** WhereButton opens the choice of where a service or resource runs: here, on a remote, or at a URL. */
export function WhereButton({ workspace, unit }: { workspace: c.Workspace; unit: string }) {
  return (
    <SetDialog
      workspace={workspace}
      units={[unit]}
      title={`Where ${unit} runs`}
      description={`Run ${unit} here, on a remote the template lists, or at a URL. localspace never starts or stops a remote, and a unit moved off this machine keeps its data.`}
      trigger={
        <Button variant="outline">
          <CloudIcon data-icon="inline-start" />
          Where it runs
        </Button>
      }
    />
  )
}
