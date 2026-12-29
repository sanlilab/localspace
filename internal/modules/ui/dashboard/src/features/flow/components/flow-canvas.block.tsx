import "@xyflow/react/dist/style.css"

import { Background, Controls, ReactFlow, type Edge, type Node } from "@xyflow/react"
import { useTheme } from "next-themes"
import { useMemo, useState } from "react"

import { nodeTypes } from "@/features/flow/components/flow-nodes"
import { edgeTypes } from "@/features/flow/components/routed-edge"
import { focused } from "@/features/flow/utils/focus.util"

interface FlowCanvasProps {
  drawing: { nodes: Node[]; edges: Edge[] }
  /** covered is how many pixels at the right the open panel covers, which the first view leaves free. */
  covered: number
}

/** FlowCanvas draws the graph. A picked card shows only what it links to. */
export function FlowCanvas({ drawing, covered }: FlowCanvasProps) {
  const { resolvedTheme } = useTheme()
  const [picked, setPicked] = useState<string>()
  const { nodes, edges } = useMemo(() => focused(drawing, picked), [drawing, picked])

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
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
      fitViewOptions={{ padding: { x: "5%", y: "5%", right: covered > 0 ? `${covered}px` : "5%" } }}
      // Far enough out that a large graph fits: the first view never shows an empty part of it.
      minZoom={0.02}
    >
      <Background gap={20} />
      <Controls showInteractive={false} />
    </ReactFlow>
  )
}
