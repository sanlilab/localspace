import { Skeleton } from "skullet/react"

import { useWorkspace } from "@/api/workspaces"
import { TabCard } from "@/components/tab-card"
import { EmptyState } from "@/components/empty-state"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ActivityTab } from "@/features/workspaces/components/activity-tab"
import { LogsTab } from "@/features/workspaces/components/logs-tab"
import { ResourcesTab } from "@/features/workspaces/components/resources-tab"
import { AbsentServices } from "@/features/workspaces/components/absent-services"
import { ServicesTab } from "@/features/workspaces/components/services-tab"
import { SourcesTab } from "@/features/workspaces/components/sources-tab"
import { WorkspaceHeader } from "@/features/workspaces/components/workspace-header"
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
  const workspace = useWorkspace(name)

  if (workspace.error) {
    return <EmptyState title={name}>{workspace.error.message}</EmptyState>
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
          <TabCard flush>
            <ServicesTab workspace={w} />
            {w.absent && w.absent.length > 0 && <AbsentServices workspace={w.name} services={w.absent} />}
          </TabCard>
        </TabsContent>
        <TabsContent value="resources">
          <TabCard flush>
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
          <TabCard flush>
            <ActivityTab workspace={w} />
          </TabCard>
        </TabsContent>
      </Tabs>
    </>
  )
}
