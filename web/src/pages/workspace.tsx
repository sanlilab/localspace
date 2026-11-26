import { useQuery } from "@tanstack/react-query"
import { getRouteApi, useNavigate } from "@tanstack/react-router"
import {
  ArrowRightLeftIcon,
  PlayIcon,
  SquareIcon,
  Trash2Icon,
} from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/api/client"
import { ActivityTab } from "@/pages/workspace/activity"
import { LogsTab } from "@/pages/workspace/logs"
import { ResourcesTab } from "@/pages/workspace/resources"
import { ServicesTab } from "@/pages/workspace/services"
import { SourcesTab } from "@/pages/workspace/sources"
import { RemoveWorkspace } from "@/pages/workspaces"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { WorkspaceUsage } from "@/components/usage-cards"
import { TabCard } from "@/components/tab-card"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { useAct } from "@/lib/act"

const route = getRouteApi("/workspaces/$name")

export function WorkspacePage() {
  const { name } = route.useParams()
  const { tab = "services", unit } = route.useSearch()
  const navigate = useNavigate()
  const [removing, setRemoving] = useState(false)
  const workspace = useQuery({
    queryKey: keys.workspace(name),
    queryFn: () => api.workspace(name),
  })

  const up = useAct(
    () => api.up(name),
    (r) =>
      r.failed.length > 0 ? `${r.failed.join(", ")} failed` : `${name} is up`
  )
  const down = useAct(
    () => api.down(name),
    () => `${name} is down`
  )
  const checkout = useAct(
    () => api.checkout(name),
    (r) =>
      `${r.workspace} now has ${r.ports.map((p) => `${p.unit} on ${String(p.port)}`).join(", ") || "no ports"}`
  )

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
    return <Skeleton className="h-64" />
  }

  const w = workspace.data
  const setTab = (t: string, u?: string) => {
    void navigate({
      to: "/workspaces/$name",
      params: { name },
      search: { tab: t, unit: u },
      replace: true,
    })
  }

  return (
    <>
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-3">
            <h1 className="font-heading text-2xl font-semibold">{w.name}</h1>
            <StatusBadge status={w.status} />
          </div>
          <p className="text-sm text-muted-foreground">
            {w.template} · {w.mode} mode · id {w.id}
          </p>
        </div>
        <div className="ml-auto flex flex-wrap gap-2">
          <Button
            disabled={up.isPending}
            onClick={() => {
              up.mutate(undefined)
            }}
          >
            {up.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <PlayIcon data-icon="inline-start" />
            )}
            Up
          </Button>
          <Button
            variant="outline"
            disabled={down.isPending}
            onClick={() => {
              down.mutate(undefined)
            }}
          >
            {down.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <SquareIcon data-icon="inline-start" />
            )}
            Down
          </Button>
          <Button
            variant="outline"
            disabled={checkout.isPending}
            title="Forward the template's own ports to this workspace"
            onClick={() => {
              checkout.mutate(undefined)
            }}
          >
            <ArrowRightLeftIcon data-icon="inline-start" />
            Checkout ports
          </Button>
          <Button
            variant="destructive"
            onClick={() => {
              setRemoving(true)
            }}
          >
            <Trash2Icon data-icon="inline-start" />
            Remove
          </Button>
          <RemoveWorkspace
            name={name}
            open={removing}
            onOpenChange={setRemoving}
            onRemoved={() => {
              void navigate({ to: "/" })
            }}
          />
        </div>
      </div>
      <WorkspaceUsage workspace={w} />
      <Tabs
        value={tab}
        onValueChange={(t) => {
          setTab(t)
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
                setTab("logs", u)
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
