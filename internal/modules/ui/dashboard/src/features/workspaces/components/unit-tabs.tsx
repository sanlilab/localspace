import { logsURL } from "@/features/workspaces/api/logs"
import type * as c from "@/types/api"
import { ShellView } from "@/components/terminal/shell-view"
import { TabCard } from "@/components/tab-card"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ChangesTab } from "@/features/workspaces/components/changes-tab"
import { CommitsTab } from "@/features/workspaces/components/commits-tab"
import { HistoryTab } from "@/features/workspaces/components/history-tab"
import {
  RefersToTab,
  ResourceUsedByTab,
  ServiceUsedByTab,
  UsesTab,
} from "@/features/workspaces/components/unit-resources-tab"
import { LogStream } from "@/features/workspaces/components/logs-tab"

/** A unit is a service or a resource of a workspace, with what the page shows for either. */
export type Unit = { kind: "service"; state: c.ServiceState } | { kind: "resource"; state: c.ResourceState }

interface UnitTabsProps {
  workspace: c.Workspace
  unit: Unit
  tab: string
  onTab: (tab: string) => void
}

/**
 * UnitTabs are a unit's logs, earlier runs and the services that use it; for a service also the services and resources
 * it depends on, what changed since it started, its commits and a terminal in it.
 */
export function UnitTabs({ workspace: w, unit, tab, onTab }: UnitTabsProps) {
  const name = unit.state.name
  // An image service has no code, and a shared service's code is its shared instance's: neither has commits here.
  const commits = unit.kind === "service" && !unit.state.image && !unit.state.shared
  // lo exec runs in the workspace's own units; a shared service runs outside it.
  const terminal = unit.kind === "service" && !unit.state.shared
  const changes = unit.kind === "service" ? (unit.state.changes?.length ?? 0) : 0

  return (
    <Tabs value={tab} onValueChange={onTab}>
      <TabsList>
        <TabsTrigger value="logs">Logs</TabsTrigger>
        {unit.kind === "service" && <TabsTrigger value="refers-to">Refers to</TabsTrigger>}
        {unit.kind === "service" && <TabsTrigger value="resources">Resources</TabsTrigger>}
        {changes > 0 && <TabsTrigger value="changes">Changes ({changes})</TabsTrigger>}
        <TabsTrigger value="used-by">{unit.kind === "service" ? "Referred by" : "Used by"}</TabsTrigger>
        <TabsTrigger value="history">Earlier runs</TabsTrigger>
        {commits && <TabsTrigger value="commits">Commits</TabsTrigger>}
        {terminal && (
          <TabsTrigger value="terminal">
            {unit.state.run === "container" ? "Container terminal" : "Terminal"}
          </TabsTrigger>
        )}
      </TabsList>
      <TabsContent value="logs">
        <TabCard>
          <LogStream url={logsURL(w.name, [name], true)} showUnit={false} />
        </TabCard>
      </TabsContent>
      {unit.kind === "service" && (
        <>
          <TabsContent value="refers-to">
            <TabCard flush>
              <RefersToTab workspace={w} service={unit.state} />
            </TabCard>
          </TabsContent>
          <TabsContent value="resources">
            <TabCard flush>
              <UsesTab workspace={w} service={unit.state} />
            </TabCard>
          </TabsContent>
        </>
      )}
      {unit.kind === "service" && changes > 0 && (
        <TabsContent value="changes">
          <TabCard flush>
            <ChangesTab workspace={w.name} service={unit.state} />
          </TabCard>
        </TabsContent>
      )}
      <TabsContent value="used-by">
        <TabCard flush>
          {unit.kind === "service" ? (
            <ServiceUsedByTab workspace={w} name={name} />
          ) : (
            <ResourceUsedByTab workspace={w} name={name} />
          )}
        </TabCard>
      </TabsContent>
      <TabsContent value="history">
        <TabCard flush>
          <HistoryTab workspace={w.name} unit={name} />
        </TabCard>
      </TabsContent>
      {commits && (
        <TabsContent value="commits">
          <TabCard flush>
            <CommitsTab workspace={w.name} service={name} />
          </TabCard>
        </TabsContent>
      )}
      {terminal && (
        <TabsContent value="terminal">
          <TabCard>
            <ShellView workspace={w.name} service={name} container={unit.state.run === "container"} />
          </TabCard>
        </TabsContent>
      )}
    </Tabs>
  )
}
