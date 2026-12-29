import { MarkerType, type Edge, type Node, type XYPosition } from "@xyflow/react"
import type { ElkExtendedEdge, ElkNode } from "elkjs/lib/elk-api.js"

import type { Place, Placed } from "@/features/flow/utils/flow.types"
import { outsideOf, placeOf, remotesOf } from "@/features/flow/utils/outside.util"
import { direct, linesOf, type Line } from "@/features/flow/utils/links.util"
import type * as c from "@/types/api"

/**
 * The size of a card at the default text size, in CSS pixels; cards are drawn in rem (these over 16), and the layout
 * scales them by the text size, so a larger text size gets larger cards rather than cut-off text.
 */
export const unitWidth = 220
export const unitHeight = 56
/** The proxy's card is wider: its address names both ports. */
export const proxyWidth = 300

/** rem turns a size at the default text size into rem, which follow the text size the dashboard is set to. */
export const rem = (px: number) => `${String(px / 16)}rem`

/** The proxy's ID in the graph's links, as the server sends it. */
export const proxyID = "proxy"

/** GroupData is what a workspace's or shared instance's box shows. */
export interface GroupData extends Record<string, unknown> {
  group: c.GraphGroup
}

/** Lane is one half of a box: its services, or the resources they keep data in. */
export type Lane = "services" | "resources"

/** LaneData is what a lane's frame shows. */
export interface LaneData extends Record<string, unknown> {
  lane: Lane
}

/** ServerData is what the frame around the resources of one server shows. */
export interface ServerData extends Record<string, unknown> {
  server: c.GraphServer
  /** shared is a server several resources use, a database each; otherwise the frame holds one resource's own. */
  shared: boolean
}

/** UnitData is what a service's or resource's card shows, and where it belongs. */
export interface UnitData extends Placed, Record<string, unknown> {
  /** remotes are the names of the remotes that the unit uses. */
  remotes?: string[]
}

/** PlaceData is what the lane of a remote, or of the external parts, shows. */
export interface PlaceData extends Record<string, unknown> {
  place: Place
}

/** ProxyData is what the proxy's card shows. */
export interface ProxyData extends Record<string, unknown> {
  proxy: c.GraphProxy
}

/** Tone is what a link reaches: a public service from the proxy, another service, a resource, a shared instance, a remote, or an external part. */
export type LinkTone = "entry" | "call" | "data" | "shared" | "remote" | "external"

/** linkColors are the links' tones, the same colors as the cards and frames they point into. */
export const linkColors: Record<LinkTone, string> = {
  entry: "#f59e0b",
  call: "#0ea5e9",
  data: "#8b5cf6",
  shared: "#10b981",
  remote: "#ec4899",
  external: "#64748b",
}

/** LinkData is the route ELK drew for a link, in the flow's coordinates, and how to draw it. */
export interface LinkData extends Record<string, unknown> {
  points: XYPosition[]
  tone: LinkTone
  /** flowing is a link between two units that answer; a dot runs along it. */
  flowing: boolean
  /** While a card is picked, faded is a link that is none of its, and strong one that is. */
  faded?: boolean
  strong?: boolean
}

/** Spec is a node before ELK places it: everything React Flow needs but where it goes. */
type Spec = Omit<Node, "id" | "position" | "parentId">

const card = (n: c.GraphNode, scale: number) => ({
  width: unitWidth * scale,
  height: unitHeight * scale,
  ...partition(n.public === true ? 0 : 1),
})
// ELK reads spacing from each frame it lays out, not from the root alone, so every frame carries it; between rows
// there is room for the links to bend and spread out.
const spacing = {
  "elk.layered.spacing.nodeNodeBetweenLayers": "72",
  "elk.layered.spacing.edgeNodeBetweenLayers": "24",
  "elk.layered.spacing.edgeEdgeBetweenLayers": "16",
  "elk.spacing.nodeNode": "48",
  "elk.spacing.edgeNode": "28",
  "elk.spacing.edgeEdge": "18",
}
// A frame's padding leaves room for its header, whose text scales with the text size.
const frame = (top: number, pad: number, scale: number) => ({
  ...spacing,
  "elk.padding": `[top=${String(top * scale)},left=${String(pad * scale)},bottom=${String(pad * scale)},right=${String(pad * scale)}]`,
})
const partition = (row: number) => ({ layoutOptions: { "elk.partitioning.partition": String(row) } })

/** Plan is a graph before ELK places it: the boxes and links it gets, and what each of them shows. */
export interface Plan {
  graph: c.Graph
  links: Line[]
  specs: Map<string, Spec>
  /** root has only what the places depend on, so a change of a status alone leaves it as it is. */
  root: ElkNode
}

/**
 * planOf puts the proxy above every group, and makes each group a box that holds a services lane above a resources lane,
 * its resources framed by the server they live on: top to bottom in the order requests travel. What a group uses
 * elsewhere is in its box too, in a lane for each remote and one for the external parts. scale is the root font size
 * over 16 px, which every card's and header's size follows.
 */
export function planOf(whole: c.Graph, scale = 1): Plan {
  const graph = direct(whole)
  const specs = new Map<string, Spec>()
  const exposed = graph.links.some((l) => l.from === proxyID)
  const links = linesOf(graph.links)
  const remotes = remotesOf(graph)

  if (exposed) {
    specs.set(proxyID, { type: "proxy", data: { proxy: graph.proxy } satisfies ProxyData })
  }

  const root: ElkNode = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "DOWN",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.edgeRouting": "ORTHOGONAL",
      "elk.json.edgeCoords": "ROOT",
      ...spacing,
      "elk.layered.nodePlacement.strategy": "BRANDES_KOEPF",
      "elk.layered.crossingMinimization.strategy": "LAYER_SWEEP",
    },
    children: [
      ...(exposed ? [{ id: proxyID, width: proxyWidth * scale, height: unitHeight * scale }] : []),
      ...graph.groups.map((g) => groupOf(g, specs, scale, remotes)),
    ],
    edges: links.map((l) => ({ id: linkID(l), sources: [l.from], targets: [l.to] })),
  }

  return { graph, links, specs, root }
}

/** linkID names a link by its ends, so its route is found again after others come or go. */
const linkID = (l: c.GraphLink) => `${l.from}\n${l.to}`

/**
 * draw is plan at the places that ELK found, with ELK's routes around the cards rather than guessed ones. The places may
 * be those of the plan before: what they do not have yet is left out.
 */
export function draw({ graph, links, specs }: Plan, placed: ElkNode): { nodes: Node[]; edges: Edge[] } {
  const nodes: Node[] = []
  position(placed, undefined, specs, nodes)

  return { nodes, edges: edgesOf(graph, links, placed.edges ?? []) }
}

/** groupOf is a group's box: its services lane, its resources lane of server frames, and a lane for each place elsewhere. */
function groupOf(g: c.GraphGroup, specs: Map<string, Spec>, scale: number, remotes: Map<string, string[]>): ElkNode {
  specs.set(g.id, { type: "box", data: { group: g } satisfies GroupData })

  const here = g.nodes.filter((n) => !placeOf(n))
  const services = here.filter((n) => n.kind !== "resource")
  const resources = here.filter((n) => n.kind === "resource")
  const lanes: ElkNode[] = []
  const unit = (n: c.GraphNode) => {
    specs.set(n.id, { type: "unit", data: { node: n, group: g, remotes: remotes.get(n.id) } satisfies UnitData })

    return { id: n.id, ...card(n, scale) }
  }

  if (services.length > 0) {
    const id = `${g.id}#services`
    specs.set(id, { type: "lane", data: { lane: "services" } satisfies LaneData })
    lanes.push({
      id,
      layoutOptions: { ...frame(40, 16, scale), "elk.partitioning.activate": "true" },
      children: services.map((n) => unit(n)),
    })
  }

  if (resources.length > 0) {
    const id = `${g.id}#resources`
    specs.set(id, { type: "lane", data: { lane: "resources" } satisfies LaneData })
    lanes.push({ id, layoutOptions: frame(40, 12, scale), children: serversOf(id, resources, specs, unit, scale) })
  }

  for (const { id: at, place, units } of outsideOf(g.nodes)) {
    const id = `${g.id}#${at}`
    specs.set(id, { type: "place", data: { place } satisfies PlaceData })
    lanes.push({ id, layoutOptions: frame(40, 12, scale), children: units.map((n) => unit(n)) })
  }

  // A shared instance's box has a second header line, the workspaces it serves.
  return { id: g.id, layoutOptions: frame(g.kind === "shared" ? 68 : 56, 20, scale), children: lanes }
}

/** serversOf frames resources by the server they live on: one frame per shared server, one per own instance. */
function serversOf(
  lane: string,
  resources: c.GraphNode[],
  specs: Map<string, Spec>,
  unit: (n: c.GraphNode) => ElkNode,
  scale: number
): ElkNode[] {
  const servers = new Map<string, c.GraphNode[]>()
  for (const n of resources) {
    // An own instance has no server ID; its resource is alone on it.
    const key = n.server?.id ?? n.id
    servers.set(key, [...(servers.get(key) ?? []), n])
  }

  return [...servers].map(([key, members]) => {
    const id = `${lane}#${key}`
    const server = members[0].server ?? { name: members[0].framework ?? "server" }
    specs.set(id, { type: "server", data: { server, shared: Boolean(server.id) } satisfies ServerData })

    return { id, layoutOptions: frame(34, 10, scale), children: members.map((n) => unit(n)) }
  })
}

/** position turns ELK's tree into React Flow nodes, each child after its parent, positioned within it. */
function position(n: ElkNode, parentId: string | undefined, specs: Map<string, Spec>, out: Node[]) {
  for (const child of n.children ?? []) {
    const spec = specs.get(child.id)
    if (!spec) {
      continue
    }

    const framed = (child.children?.length ?? 0) > 0
    out.push({
      ...spec,
      id: child.id,
      parentId,
      extent: parentId ? "parent" : undefined,
      position: { x: child.x ?? 0, y: child.y ?? 0 },
      // React Flow turns pointer events off on nodes that are neither draggable nor selectable, which would leave the
      // open buttons on cards and boxes unclickable.
      style: { ...(framed ? { width: child.width, height: child.height } : {}), pointerEvents: "all" },
      draggable: false,
      // A card can be picked, to see only what it links to; a frame cannot.
      selectable: !framed,
    })

    if (framed) {
      out.push(titleOf(child, spec))
    }

    position(child, child.id, specs, out)
  }
}

const titled = "-title"

/** titleOf is the title of a frame. It is a node of its own, above the links, so a link that enters runs behind it. */
function titleOf(framed: ElkNode, { type = "", data }: Spec): Node {
  return {
    id: `${framed.id}#title`,
    type: type + titled,
    data,
    parentId: framed.id,
    position: { x: 0, y: 0 },
    style: { maxWidth: framed.width, pointerEvents: "all" },
    zIndex: 2,
    draggable: false,
    selectable: false,
  }
}

/** isUnit is a node that is the card of a service or resource. */
export function isUnit(n: Node): n is Node<UnitData> {
  return n.type === "unit"
}

/** isTitle is a node that is the title of the frame around it. */
export function isTitle(n: Node) {
  return n.type?.endsWith(titled) === true
}

function edgesOf(graph: c.Graph, links: Line[], routed: ElkExtendedEdge[]): Edge[] {
  const nodes = new Map(graph.groups.flatMap((group) => group.nodes.map((node) => [node.id, { node, group }] as const)))
  const answers = (id: string) =>
    id === proxyID ? graph.proxy.status === "running" : live(nodes.get(id)?.node.status ?? "")

  const routes = new Map(routed.map((e) => [e.id, e.sections?.[0]]))

  return links.flatMap((l) => {
    const section = routes.get(linkID(l))
    if (!section) {
      return []
    }

    const points = [section.startPoint, ...(section.bendPoints ?? []), section.endPoint]
    const tone = toneOf(l, nodes.get(l.from)?.group, nodes.get(l.to))
    const arrow = { type: MarkerType.ArrowClosed, color: linkColors[tone], width: 16, height: 16 }

    return {
      id: linkID(l),
      source: l.from,
      target: l.to,
      type: "routed",
      selectable: false,
      focusable: false,
      markerEnd: arrow,
      markerStart: l.both ? arrow : undefined,
      data: { points, tone, flowing: answers(l.from) && answers(l.to) } satisfies LinkData,
    }
  })
}

function toneOf(l: c.GraphLink, from: c.GraphGroup | undefined, to?: Placed): LinkTone {
  if (l.from === proxyID) {
    return "entry"
  }

  const place = to && placeOf(to.node)
  if (place) {
    return place.kind
  }

  if (to?.group.kind === "shared" && from?.id !== to.group.id) {
    return "shared"
  }

  return to?.node.kind === "resource" ? "data" : "call"
}

/** live is a unit that answers: a running service, a ready resource or a remote that answers its check. */
export function live(status: string) {
  return status === "running" || status === "ready" || status === "reachable"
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
