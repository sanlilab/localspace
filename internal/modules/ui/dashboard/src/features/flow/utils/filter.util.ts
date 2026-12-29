import type { Filters } from "@/features/flow/utils/filters.types"
import { placeOf } from "@/features/flow/utils/outside.util"
import { live } from "@/features/flow/utils/layout"
import * as c from "@/types/api"

/** filtered is graph with only what filters let through, and only the links between those. */
export function filtered(graph: c.Graph, filters: Filters): c.Graph {
  const running = filters.running === false ? undefined : runningOf(graph)
  const groups = graph.groups
    .flatMap((g) =>
      chosen(g, filters.workspace ?? [])
        ? [{ ...g, nodes: g.nodes.filter((n) => shown(n, filters) && running?.has(n.id) !== false) }]
        : []
    )
    .filter((g) => g.nodes.length > 0)
  const ids = new Set([c.GraphProxyID, ...groups.flatMap((g) => g.nodes.map((n) => n.id))])

  return { ...graph, groups, links: graph.links.filter((l) => ids.has(l.from) && ids.has(l.to)) }
}

/** runningOf are the units of graph that run here, and what runs elsewhere that one of them uses. */
function runningOf(graph: c.Graph): Set<string> {
  const nodes = graph.groups.flatMap((g) => g.nodes)
  const here = new Set(nodes.flatMap((n) => (!n.remote && live(n.status) ? [n.id] : [])))
  const used = new Set(graph.links.flatMap((l) => (here.has(l.from) ? [l.to] : [])))

  return new Set([...here, ...nodes.flatMap((n) => (n.remote && used.has(n.id) ? [n.id] : []))])
}

/** workspacesOf are the names that the workspace filter offers. */
export function workspacesOf(graph: c.Graph) {
  return graph.groups.flatMap((g) => (g.kind === c.GroupWorkspace ? [g.name] : []))
}

function chosen(g: c.GraphGroup, workspaces: string[]) {
  return workspaces.length === 0 || workspaces.some((w) => g.name === w || g.users?.includes(w) === true)
}

function shown(n: c.GraphNode, { resources, remotes, external }: Filters) {
  const place = placeOf(n)?.kind

  return (
    (resources !== false || n.kind !== "resource") &&
    (remotes !== false || place !== "remote") &&
    (external !== false || place !== "external")
  )
}
