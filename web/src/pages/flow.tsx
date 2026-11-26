import "@xyflow/react/dist/style.css"

import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import {
  Background,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  type Node,
  type NodeProps,
} from "@xyflow/react"
import { BoxesIcon, UsersIcon } from "lucide-react"
import { useTheme } from "next-themes"

import { api, keys } from "@/api/client"
import { FrameworkLogo, ServiceLogo } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { cn } from "@/lib/utils"
import { layout, live, unitHeight, unitWidth, type GroupData, type UnitData } from "@/pages/flow/layout"

// "box", not React Flow's built-in "group", which draws its own frame around ours.
const nodeTypes = { box: GroupBox, unit: UnitCard }

/** FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows. */
export function FlowPage() {
  const navigate = useNavigate()
  const { resolvedTheme } = useTheme()
  const graph = useQuery({ queryKey: keys.graph, queryFn: api.graph })
  const placed = useQuery({
    queryKey: [...keys.graph, "layout", graph.data],
    queryFn: () => (graph.data ? layout(graph.data) : null),
    enabled: graph.data !== undefined,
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
    <div className="-m-6 h-[calc(100svh-3.5rem-1px)]">
      {placed.data && (
        <ReactFlow
          nodes={placed.data.nodes}
          edges={placed.data.edges}
          nodeTypes={nodeTypes}
          forceColorMode={resolvedTheme === "dark" ? "dark" : "light"}
          defaultEdgeOptions={{ markerEnd: { type: MarkerType.ArrowClosed } }}
          nodesConnectable={false}
          fitView
          fitViewOptions={{ padding: 0.15 }}
          minZoom={0.2}
          onNodeClick={(_, node) => {
            if (isUnit(node) && node.data.group.kind === "workspace") {
              void navigate({
                to: "/workspaces/$name/units/$unit",
                params: { name: node.data.group.name, unit: node.data.node.name },
              })
            }
          }}
        >
          <Background gap={20} />
          <Controls showInteractive={false} />
          <MiniMap pannable zoomable className="rounded-lg border" />
        </ReactFlow>
      )}
    </div>
  )
}

/** isUnit tells a service's or resource's card from a group's box. */
function isUnit(node: Node): node is Node<UnitData> {
  return node.type === "unit"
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
        <span className="text-sm font-semibold">{group.name}</span>
        <span className="text-xs text-muted-foreground">{shared ? "shared instance" : "workspace"}</span>
        <StatusBadge status={group.status} />
      </div>
    </div>
  )
}

/** UnitCard is a service or resource: its logo, its name and where it answers, nothing more. */
function UnitCard({ data }: NodeProps<Node<UnitData>>) {
  const { node, group } = data

  return (
    <div
      className={cn(
        "flex items-center gap-2.5 rounded-lg border bg-card px-3 shadow-sm",
        group.kind === "workspace" && "cursor-pointer hover:border-foreground/30"
      )}
      style={{ width: unitWidth, height: unitHeight }}
    >
      <Handle type="target" position={Position.Left} className="opacity-0" />
      <span className="relative">
        {node.kind === "service" ? (
          <ServiceLogo framework={node.framework} run={node.run} />
        ) : (
          <FrameworkLogo framework={node.framework} />
        )}
        <span
          className={cn(
            "absolute -right-0.5 -bottom-0.5 size-2 rounded-full ring-2 ring-card",
            live(node.status) ? "bg-emerald-500" : node.status === "failed" ? "bg-red-500" : "bg-zinc-400"
          )}
        />
      </span>
      <div className="min-w-0">
        <div className="truncate text-sm font-medium">{node.name}</div>
        <div className="truncate font-mono text-[11px] text-muted-foreground">{node.address ?? node.status}</div>
      </div>
      <Handle type="source" position={Position.Right} className="opacity-0" />
    </div>
  )
}
