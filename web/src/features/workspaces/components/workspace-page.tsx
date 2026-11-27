import { useQuery } from "@tanstack/react-query"
import { Skeleton } from "skullet/react"

import { TabCard } from "@/components/tab-card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ActivityTab } from "@/features/workspaces/components/activity-tab"
import { LogsTab } from "@/features/workspaces/components/logs-tab"
import { ResourcesTab } from "@/features/workspaces/components/resources-tab"
import { ServicesTab } from "@/features/workspaces/components/services-tab"
import { SourcesTab } from "@/features/workspaces/components/sources-tab"
import { WorkspaceHeader } from "@/features/workspaces/components/workspace-header"
import { api, keys } from "@/lib/api-client"
import { sampleWorkspace } from "@/lib/samples"

interface WorkspacePageProps {
  name: string
  /** tab is the open tab; unit narrows the logs tab to one service or resource. */
  tab: string
  unit?: string
  onTab: (tab: string, unit?: string) => void
}

/** WorkspacePage is one workspace: its header, usage, and tabs of services, resources, sources, logs and activity. */
export function WorkspacePage({ name, tab, unit, onTab }: WorkspacePageProps) {
  const workspace = useQuery({
    queryKey: keys.workspace(name),
    queryFn: () => api.workspace(name),
  })

  if (workspace.error) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>{name}</EmptyTitle>
          <EmptyDescription>{workspace.error.message}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  if (workspace.data === undefined) {
    return (
      <Skeleton loading label="Loading the workspace">
        <WorkspaceHeader workspace={sampleWorkspace} />
      </Skeleton>
    )
  }

  const w = workspace.data

  return (
    <>
      <WorkspaceHeader workspace={w} />
      <Tabs
        value={tab}
        onValueChange={(t) => {
          onTab(t)
        }}
      >
        <TabsList>
          <TabsTrigger value="services">Services</TabsTrigger>
          <TabsTrigger value="resources">Resources</TabsTrigger>
          <TabsTrigger value="sources">Sources</TabsTrigger>
          <TabsTrigger value="logs">Logs</TabsTrigger>
          <TabsTrigger value="activity">Activity</TabsTrigger>
        </TabsList>
        <TabsContent value="services">
          <TabCard>
            <ServicesTab workspace={w} />
          </TabCard>
        </TabsContent>
        <TabsContent value="resources">
          <TabCard>
            <ResourcesTab workspace={w} />
          </TabCard>
        </TabsContent>
        <TabsContent value="sources">
          <TabCard>
            <SourcesTab workspace={w} />
          </TabCard>
        </TabsContent>
        <TabsContent value="logs">
          <TabCard>
            <LogsTab
              workspace={w}
              unit={unit}
              onUnit={(u) => {
                onTab("logs", u)
              }}
            />
          </TabCard>
        </TabsContent>
        <TabsContent value="activity">
          <TabCard>
            <ActivityTab workspace={w} />
          </TabCard>
        </TabsContent>
      </Tabs>
    </>
  )
}
