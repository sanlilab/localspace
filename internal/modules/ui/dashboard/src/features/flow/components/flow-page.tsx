import "@xyflow/react/dist/style.css"

import { Background, Controls, ReactFlow } from "@xyflow/react"
import { BoxesIcon } from "lucide-react"
import { useTheme } from "next-themes"
import { useMemo, useState } from "react"

import { EmptyState } from "@/components/empty-state"
import { useGraph, useGraphLayout } from "@/features/flow/api/get-graph"
import { nodeTypes } from "@/features/flow/components/flow-nodes"
import { edgeTypes } from "@/features/flow/components/routed-edge"
import { focused } from "@/features/flow/utils/focus.util"
import { useRootScale } from "@/stores/display-settings"

/**
 * FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows.
 * A picked card shows only what it links to.
 */
export function FlowPage() {
  const { resolvedTheme } = useTheme()
  const scale = useRootScale()
  const graph = useGraph()
  const placed = useGraphLayout(graph.data, scale)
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
    <div className="-m-4 h-[calc(100svh-5.5rem-1px)] md:-m-6 md:h-[calc(100svh-3.5rem-1px)]">
      {drawing && (
        <ReactFlow
          // A new text size remounts the flow, so the view fits the larger or smaller cards.
          key={scale}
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
