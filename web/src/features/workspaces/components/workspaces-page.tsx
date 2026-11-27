import { BoxesIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { useSharedInstances, useWorkspaces } from "@/api/workspaces"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { SharedCard } from "@/features/workspaces/components/shared-card"
import { UsageOverview } from "@/features/workspaces/components/usage-cards"
import { WorkspaceTable } from "@/features/workspaces/components/workspaces-table"
import { sampleWorkspaces } from "@/lib/samples"

/** WorkspacesPage is every workspace and shared instance on this machine, with what they use. */
export function WorkspacesPage() {
  const workspaces = useWorkspaces()
  const shared = useSharedInstances()

  return (
    <>
      <UsageOverview workspaces={workspaces.data ?? []} shared={shared.data ?? []} />
      <Card>
        <CardHeader>
          <CardTitle>Workspaces</CardTitle>
          <CardDescription>
            Every copy of a template on this machine, from the CLI or from here. Usage is sampled every 2 s; charts show
            the last 2 minutes.
          </CardDescription>
        </CardHeader>
        <CardContent className="card-flush">
          <Skeleton data={workspaces.data} sample={sampleWorkspaces} label="Loading workspaces">
            {(list) => (list.length === 0 ? <NoWorkspaces /> : <WorkspaceTable workspaces={list} />)}
          </Skeleton>
        </CardContent>
      </Card>
      {shared.data !== undefined && shared.data.length > 0 && <SharedCard instances={shared.data} />}
    </>
  )
}

function NoWorkspaces() {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <BoxesIcon />
        </EmptyMedia>
        <EmptyTitle>No workspaces yet</EmptyTitle>
        <EmptyDescription>
          Create one with New workspace, or run <code>lo new</code>.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}
