import type { Edge, Node, XYPosition } from "@xyflow/react"
import ELK, { type ElkExtendedEdge, type ElkNode } from "elkjs/lib/elk.bundled.js"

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

/** LinkData is the route ELK drew for a link, in the flow's coordinates. */
export interface LinkData extends Record<string, unknown> {
  points: XYPosition[]
}

const elk = new ELK()

/**
 * Rows of a box, top to bottom: what has a public URL (where a request comes in), the other services, then the
 * resources they keep data in.
 */
function row(n: c.GraphNode) {
  if (n.kind === "resource") {
    return 2
  }

  return n.address && !n.address.startsWith("127.0.0.1") ? 0 : 1
}

/**
 * layout places every group as a box around its units, top to bottom in the order requests travel: public services,
 * then the services they call, then resources. ELK also routes the links, around the cards, so the page draws its
 * routes rather than guessing new ones.
 */
export async function layout(graph: c.Graph): Promise<{ nodes: Node[]; edges: Edge[] }> {
  const root: ElkNode = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "DOWN",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.edgeRouting": "ORTHOGONAL",
      "elk.json.edgeCoords": "ROOT",
      "elk.partitioning.activate": "true",
      "elk.layered.spacing.nodeNodeBetweenLayers": "56",
      "elk.spacing.nodeNode": "40",
      "elk.spacing.edgeNode": "20",
      "elk.spacing.edgeEdge": "12",
      "elk.layered.nodePlacement.strategy": "BRANDES_KOEPF",
      "elk.layered.crossingMinimization.strategy": "LAYER_SWEEP",
    },
    children: graph.groups.map((g) => ({
      id: g.id,
      layoutOptions: { "elk.padding": "[top=56,left=24,bottom=24,right=24]", "elk.partitioning.activate": "true" },
      children: g.nodes.map((n) => ({
        id: n.id,
        width: unitWidth,
        height: unitHeight,
        layoutOptions: { "elk.partitioning.partition": String(row(n)) },
      })),
    })),
    edges: graph.links.map((l, i) => ({ id: `link-${String(i)}`, sources: [l.from], targets: [l.to] })),
  }

  const placed = await elk.layout(root)

  return { nodes: nodesOf(graph, placed), edges: edgesOf(graph, placed.edges ?? []) }
}

function nodesOf(graph: c.Graph, placed: ElkNode): Node[] {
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
          selectable: false,
        })
      }
    }
  }

  return nodes
}

function edgesOf(graph: c.Graph, routed: ElkExtendedEdge[]): Edge[] {
  const running = new Set(graph.groups.flatMap((g) => g.nodes.filter((n) => live(n.status)).map((n) => n.id)))

  return graph.links.map((l, i) => {
    const section = routed.find((e) => e.id === `link-${String(i)}`)?.sections?.[0]
    const points = section ? [section.startPoint, ...(section.bendPoints ?? []), section.endPoint] : []

    return {
      id: `link-${String(i)}`,
      source: l.from,
      target: l.to,
      type: "routed",
      animated: running.has(l.from) && running.has(l.to),
      data: { points } satisfies LinkData,
    }
  })
}

/** live is a unit that answers: a running service or a ready resource. */
export function live(status: string) {
  return status === "running" || status === "ready"
}

/** routePath draws ELK's route as a path, rounding each corner a little. */
export function routePath(points: XYPosition[], radius = 8) {
  if (points.length === 0) {
    return ""
  }

  let d = `M${String(points[0].x)},${String(points[0].y)}`

  for (let i = 1; i < points.length - 1; i++) {
    const [prev, at, next] = [points[i - 1], points[i], points[i + 1]]
    const r = Math.min(
      radius,
      Math.hypot(at.x - prev.x, at.y - prev.y) / 2,
      Math.hypot(next.x - at.x, next.y - at.y) / 2
    )
    const before = toward(at, prev, r)
    const after = toward(at, next, r)
    d += `L${String(before.x)},${String(before.y)}Q${String(at.x)},${String(at.y)} ${String(after.x)},${String(after.y)}`
  }

  const last = points.at(-1) ?? points[0]

  return `${d}L${String(last.x)},${String(last.y)}`
}

/** toward is the point distance d from a on the way to b. */
function toward(a: XYPosition, b: XYPosition, d: number): XYPosition {
  const length = Math.hypot(b.x - a.x, b.y - a.y) || 1

  return { x: a.x + ((b.x - a.x) / length) * d, y: a.y + ((b.y - a.y) / length) * d }
}
