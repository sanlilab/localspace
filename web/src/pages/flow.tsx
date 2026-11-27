import "@xyflow/react/dist/style.css"

import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import {
  Background,
  BaseEdge,
  Controls,
  Handle,
  MiniMap,
  Position,
  ReactFlow,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeProps,
} from "@xyflow/react"
import {
  ArrowUpRightIcon,
  BoxesIcon,
  DatabaseIcon,
  GlobeIcon,
  HardDriveIcon,
  ServerIcon,
  UsersIcon,
} from "lucide-react"
import { useTheme } from "next-themes"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/api/client"
import { sampleGraph } from "@/api/samples"
import { UnitAvatar } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"
import {
  layout,
  linkColors,
  proxyWidth,
  routePath,
  unitHeight,
  unitWidth,
  type GroupData,
  type LaneData,
  type LinkData,
  type ProxyData,
  type ServerData,
  type UnitData,
} from "@/pages/flow/layout"

// "box", not React Flow's built-in "group", which draws its own frame around ours.
const nodeTypes = { box: GroupBox, lane: LaneFrame, server: ServerFrame, unit: UnitCard, proxy: ProxyCard }
const edgeTypes = { routed: RoutedEdge }

/** FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows. */
export function FlowPage() {
  const { resolvedTheme } = useTheme()
  const graph = useQuery({ queryKey: keys.graph, queryFn: api.graph })
  // Until the graph arrives, a sample one is laid out and drawn as a skeleton, so the page has its shape at once.
  const shown = graph.data ?? sampleGraph
  const placed = useQuery({
    queryKey: [...keys.graph, "layout", shown],
    queryFn: async () => ({ ...(await layout(shown)), sample: shown === sampleGraph }),
    placeholderData: (previous) => previous,
  })

  if (graph.data?.groups.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <BoxesIcon />
          </EmptyMedia>
          <EmptyTitle>Nothing to draw yet</EmptyTitle>
          <EmptyDescription>Create a workspace; its services and what they use appear here.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <div className="-m-6">
      {placed.data && (
        <Skeleton loading={placed.data.sample} label="Drawing the flow">
          {/* The height sits inside the skeleton: its wrappers do not pass a parent's height on. */}
          <div className="h-[calc(100svh-3.5rem-1px)]">
            <ReactFlow
              // A new mount when the real graph's layout replaces the sample's, so the view fits what is really there.
              key={placed.data.sample ? "sample" : "graph"}
              nodes={placed.data.nodes}
              edges={placed.data.edges}
              nodeTypes={nodeTypes}
              edgeTypes={edgeTypes}
              forceColorMode={resolvedTheme === "dark" ? "dark" : "light"}
              nodesConnectable={false}
              fitView
              fitViewOptions={{ padding: 0.1 }}
              minZoom={0.2}
            >
              <Background gap={20} />
              <Controls showInteractive={false} />
              <MiniMap pannable zoomable className="rounded-lg border" />
            </ReactFlow>
          </div>
        </Skeleton>
      )}
    </div>
  )
}

/** RoutedEdge draws a link along the route ELK found, in its tone, with a dot running along it while both ends answer. */
function RoutedEdge({ id, data, markerEnd }: EdgeProps<Edge<LinkData>>) {
  const path = routePath(data?.points ?? [])
  const color = linkColors[data?.tone ?? "call"]

  return (
    <>
      <BaseEdge id={id} path={path} markerEnd={markerEnd} style={{ stroke: color, strokeWidth: 1.75 }} />
      {data?.flowing === true && (
        <circle r={3.5} fill={color}>
          <animateMotion dur="2.4s" repeatCount="indefinite" path={path} />
        </circle>
      )}
    </>
  )
}

/** LaneFrame is the services or the resources half of a box, labelled. */
function LaneFrame({ data }: NodeProps<Node<LaneData>>) {
  const services = data.lane === "services"

  return (
    <div className="size-full rounded-lg border border-dashed border-foreground/15 bg-background/60">
      <div
        className={cn(
          "flex items-center gap-1.5 px-3 pt-2.5 text-xs font-medium",
          services ? "text-sky-600 dark:text-sky-400" : "text-violet-600 dark:text-violet-400"
        )}
      >
        {services ? <ServerIcon className="size-3.5" /> : <DatabaseIcon className="size-3.5" />}
        {services ? "Services" : "Resources"}
      </div>
    </div>
  )
}

/** ServerFrame is the server some resources live on: a resource's own instance, or one server holding a database each. */
function ServerFrame({ data }: NodeProps<Node<ServerData>>) {
  return (
    <div
      className={cn(
        "size-full rounded-lg border",
        data.shared ? "border-violet-500/50 bg-violet-500/5" : "border-dashed border-foreground/15"
      )}
    >
      <div className="flex items-center gap-1.5 px-2.5 pt-2 text-[11px] text-muted-foreground">
        <HardDriveIcon className={cn("size-3", data.shared && "text-violet-500")} />
        <span className="truncate">{data.server.name}</span>
      </div>
    </div>
  )
}

/** ProxyCard is where requests to public URLs enter, before the proxy hands them to a service. */
function ProxyCard({ data }: NodeProps<Node<ProxyData>>) {
  const { proxy } = data

  return (
    <div
      className="flex items-center gap-2.5 rounded-lg border-2 border-amber-500/50 bg-amber-50 px-3 shadow-sm dark:bg-amber-500/10"
      style={{ width: proxyWidth, height: unitHeight }}
    >
      <span className="relative flex size-7 items-center justify-center rounded-md bg-amber-500/15 text-amber-600">
        <GlobeIcon className="size-4" />
        <span
          className={cn(
            "absolute -right-0.5 -bottom-0.5 size-2 rounded-full ring-2 ring-amber-50 dark:ring-transparent",
            proxy.status === "running" ? "bg-emerald-500" : "bg-zinc-400"
          )}
        />
      </span>
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">
          Proxy <span className="font-normal text-muted-foreground">· {proxy.name}</span>
        </div>
        <div className="truncate font-mono text-[11px] text-muted-foreground">{proxy.address}</div>
      </div>
      <Handle type="source" position={Position.Bottom} className="opacity-0" />
    </div>
  )
}

/** GroupBox is a workspace's box, or a shared instance's, titled with its name and status. */
function GroupBox({ data }: NodeProps<Node<GroupData>>) {
  const { group } = data
  const shared = group.kind === "shared"

  return (
    <div
      className={cn(
        "size-full rounded-xl border-2",
        shared
          ? "border-dashed border-emerald-500/50 bg-emerald-500/5"
          : "border-indigo-500/40 bg-indigo-500/5 dark:bg-indigo-500/10"
      )}
    >
      <div className="flex items-center gap-2 px-4 pt-3">
        <span
          className={cn(
            "flex size-6 items-center justify-center rounded-md",
            shared ? "bg-emerald-500/15 text-emerald-600" : "bg-indigo-500/15 text-indigo-600"
          )}
        >
          {shared ? <UsersIcon className="size-3.5" /> : <BoxesIcon className="size-3.5" />}
        </span>
        <span className="text-sm font-semibold whitespace-nowrap">{group.name}</span>
        {!shared && <span className="text-xs text-muted-foreground">workspace</span>}
        <StatusBadge status={group.status} />
        {!shared && (
          <OpenButton label={`Open ${group.name}`}>
            <Link to="/workspaces/$name" params={{ name: group.name }}>
              <ArrowUpRightIcon />
            </Link>
          </OpenButton>
        )}
      </div>
      {shared && (
        <p className="truncate px-4 pt-0.5 text-xs text-muted-foreground">
          shared by {group.users?.join(", ") ?? "no workspace"}
        </p>
      )}
    </div>
  )
}

/** UnitCard is a service or resource: its logo, its name and where it answers, and a button to its page. */
function UnitCard({ data }: NodeProps<Node<UnitData>>) {
  const { node, group } = data

  return (
    <div
      className="flex items-center gap-2.5 rounded-lg border bg-card pr-1 pl-3 shadow-sm"
      style={{ width: unitWidth, height: unitHeight }}
    >
      <Handle type="target" position={Position.Top} className="opacity-0" />
      <UnitAvatar framework={node.framework} run={node.run} status={node.status} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">{node.name}</div>
        <div className="truncate font-mono text-[11px] text-muted-foreground">{node.address ?? node.status}</div>
      </div>
      {group.kind === "workspace" && (
        <OpenButton label={`Open ${node.name}`}>
          <Link to="/workspaces/$name/units/$unit" params={{ name: group.name, unit: node.name }}>
            <ArrowUpRightIcon />
          </Link>
        </OpenButton>
      )}
      <Handle type="source" position={Position.Bottom} className="opacity-0" />
    </div>
  )
}

/** OpenButton is a small icon link to a page, named in its tooltip. */
function OpenButton({ label, children }: { label: string; children: React.ReactElement }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon-xs" aria-label={label} className="ml-auto text-muted-foreground" asChild>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}
