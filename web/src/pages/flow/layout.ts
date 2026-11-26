import type { Edge, Node } from "@xyflow/react"
import ELK, { type ElkNode } from "elkjs/lib/elk.bundled.js"

import type * as c from "@/api/contract"

/** The size of a unit's card; the layout leaves room for it. */
export const unitWidth = 220
export const unitHeight = 56

/** GroupData is what a workspace's or shared instance's box shows. */
export interface GroupData extends Record<string, unknown> {
  group: c.GraphGroup
}

/** UnitData is what a service's or resource's card shows, and where it belongs. */
export interface UnitData extends Record<string, unknown> {
  node: c.GraphNode
  group: c.GraphGroup
}

const elk = new ELK()

/**
 * layout places every group as a box around its units, laid out left to right in the order references run, so a
 * service sits left of what it uses; links cross boxes to reach shared instances.
 */
export async function layout(graph: c.Graph): Promise<{ nodes: Node[]; edges: Edge[] }> {
  const root: ElkNode = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "RIGHT",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.layered.spacing.nodeNodeBetweenLayers": "64",
      "elk.spacing.nodeNode": "28",
      "elk.layered.nodePlacement.strategy": "NETWORK_SIMPLEX",
    },
    children: graph.groups.map((g) => ({
      id: g.id,
      layoutOptions: { "elk.padding": "[top=52,left=20,bottom=20,right=20]" },
      children: g.nodes.map((n) => ({ id: n.id, width: unitWidth, height: unitHeight })),
    })),
    edges: graph.links.map((l, i) => ({ id: `link-${String(i)}`, sources: [l.from], targets: [l.to] })),
  }

  const placed = await elk.layout(root)
  const nodes: Node[] = []

  for (const box of placed.children ?? []) {
    const group = graph.groups.find((g) => g.id === box.id)
    if (!group) {
      continue
    }

    nodes.push({
      id: group.id,
      type: "box",
      position: { x: box.x ?? 0, y: box.y ?? 0 },
      style: { width: box.width, height: box.height },
      data: { group } satisfies GroupData,
      selectable: false,
      draggable: false,
    })

    for (const unit of box.children ?? []) {
      const node = group.nodes.find((n) => n.id === unit.id)
      if (node) {
        nodes.push({
          id: node.id,
          type: "unit",
          parentId: group.id,
          extent: "parent",
          position: { x: unit.x ?? 0, y: unit.y ?? 0 },
          data: { node, group } satisfies UnitData,
          draggable: false,
        })
      }
    }
  }

  const running = new Set(graph.groups.flatMap((g) => g.nodes.filter((n) => live(n.status)).map((n) => n.id)))
  const edges: Edge[] = graph.links.map((l, i) => ({
    id: `link-${String(i)}`,
    source: l.from,
    target: l.to,
    type: "smoothstep",
    animated: running.has(l.from) && running.has(l.to),
  }))

  return { nodes, edges }
}

/** live is a unit that answers: a running service or a ready resource. */
export function live(status: string) {
  return status === "running" || status === "ready"
}
