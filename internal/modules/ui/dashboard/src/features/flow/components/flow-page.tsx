import "@xyflow/react/dist/style.css"

import { Background, Controls, ReactFlow } from "@xyflow/react"
import { BoxesIcon } from "lucide-react"
import { useTheme } from "next-themes"

import { EmptyState } from "@/components/empty-state"
import { useGraph, useGraphLayout } from "@/features/flow/api/get-graph"
import { nodeTypes } from "@/features/flow/components/flow-nodes"
import { edgeTypes } from "@/features/flow/components/routed-edge"
import { useRootScale } from "@/stores/display-settings"

/** FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows. */
export function FlowPage() {
  const { resolvedTheme } = useTheme()
  const scale = useRootScale()
  const graph = useGraph()
  const placed = useGraphLayout(graph.data, scale)

  if (graph.data?.groups.length === 0) {
    return (
      <EmptyState icon={BoxesIcon} title="Nothing to draw yet">
        Create a workspace; its services and what they use appear here.
      </EmptyState>
    )
  }

  return (
    <div className="-m-4 h-[calc(100svh-5.5rem-1px)] md:-m-6 md:h-[calc(100svh-3.5rem-1px)]">
      {placed.data && (
        <ReactFlow
          // A new text size remounts the flow, so the view fits the larger or smaller cards.
          key={scale}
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
        </ReactFlow>
      )}
    </div>
  )
}
