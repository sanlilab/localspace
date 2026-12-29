import "@xyflow/react/dist/style.css"

import { useNavigate, useSearch } from "@tanstack/react-router"
import { Background, Controls, ReactFlow } from "@xyflow/react"
import { BoxesIcon } from "lucide-react"
import { useTheme } from "next-themes"
import { useMemo, useState } from "react"

import { EmptyState } from "@/components/empty-state"
import { useGraph, useGraphLayout } from "@/features/flow/api/get-graph"
import { nodeTypes } from "@/features/flow/components/flow-nodes"
import { FlowView } from "@/features/flow/components/flow-view.block"
import { edgeTypes } from "@/features/flow/components/routed-edge"
import { setFlowMotion, useFlowMotion } from "@/features/flow/stores/flow-motion.store"
import { filtered, workspacesOf } from "@/features/flow/utils/filter.util"
import { focused } from "@/features/flow/utils/focus.util"
import { useRootScale } from "@/stores/display-settings"

/**
 * FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows.
 * A picked card shows only what it links to, and the View menu leaves parts out.
 */
export function FlowPage() {
  const { resolvedTheme } = useTheme()
  const scale = useRootScale()
  const motion = useFlowMotion()
  const filters = useSearch({ from: "/flow" })
  const navigate = useNavigate({ from: "/flow" })
  const graph = useGraph()
  const shown = useMemo(() => graph.data && filtered(graph.data, filters), [graph.data, filters])
  const placed = useGraphLayout(shown, scale, JSON.stringify([scale, filters]))
  const [picked, setPicked] = useState<string>()
  const drawing = useMemo(() => placed.data && focused(placed.data, picked), [placed.data, picked])

  if (graph.data?.groups.length === 0) {
    return (
      <EmptyState icon={BoxesIcon} title="Nothing to draw yet">
        Create a workspace; its services and what they use appear here.
      </EmptyState>
    )
  }

  return (
    <div className="relative -m-4 h-[calc(100svh-5.5rem-1px)] md:-m-6 md:h-[calc(100svh-3.5rem-1px)]">
      {drawing?.nodes.length === 0 && (
        <EmptyState icon={BoxesIcon} title="Nothing to draw" className="h-full">
          The View menu leaves everything out.
        </EmptyState>
      )}
      {drawing && drawing.nodes.length > 0 && (
        <ReactFlow
          // Another text size or filter remounts the flow, so the view fits what it draws now.
          key={placed.data?.view}
          nodes={drawing.nodes}
          edges={drawing.edges}
          // A click or Enter picks a card; Escape or a click on the background drops it.
          onNodesChange={(changes) => {
            for (const change of changes) {
              if (change.type === "select") {
                setPicked((now) => (change.selected ? change.id : now === change.id ? undefined : now))
              }
            }
          }}
          onNodeClick={(_, node) => {
            if (node.selectable !== true) {
              setPicked(undefined)
            }
          }}
          nodeTypes={nodeTypes}
          edgeTypes={edgeTypes}
          forceColorMode={resolvedTheme === "dark" ? "dark" : "light"}
          nodesConnectable={false}
          fitView
          fitViewOptions={{ padding: "5%" }}
          minZoom={0.2}
        >
          <Background gap={20} />
          <Controls showInteractive={false} />
        </ReactFlow>
      )}
      {/* Outside the flow, which a filter remounts: the menu stays open. */}
      {graph.data && (
        <div className="absolute top-4 right-4">
          <FlowView
            filters={filters}
            onFilters={(next) => void navigate({ search: next, replace: true })}
            workspaces={workspacesOf(graph.data)}
            motion={motion}
            onMotion={setFlowMotion}
          />
        </div>
      )}
    </div>
  )
}
