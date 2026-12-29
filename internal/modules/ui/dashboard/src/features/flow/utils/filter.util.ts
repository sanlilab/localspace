import type { Filters } from "@/features/flow/utils/filters.types"
import { placeOf } from "@/features/flow/utils/outside.util"
import { live } from "@/features/flow/utils/layout"
import * as c from "@/types/api"

/** filtered is graph with only what filters let through, and only the links between those. */
export function filtered(graph: c.Graph, filters: Filters): c.Graph {
  const groups = graph.groups
    .flatMap((g) =>
      chosen(g, filters.workspace ?? []) ? [{ ...g, nodes: g.nodes.filter((n) => shown(n, filters)) }] : []
    )
    .filter((g) => g.nodes.length > 0)
  const ids = new Set([c.GraphProxyID, ...groups.flatMap((g) => g.nodes.map((n) => n.id))])

  return { ...graph, groups, links: graph.links.filter((l) => ids.has(l.from) && ids.has(l.to)) }
}

/** workspacesOf are the names that the workspace filter offers. */
export function workspacesOf(graph: c.Graph) {
  return graph.groups.flatMap((g) => (g.kind === c.GroupWorkspace ? [g.name] : []))
}

function chosen(g: c.GraphGroup, workspaces: string[]) {
  return workspaces.length === 0 || workspaces.some((w) => g.name === w || g.users?.includes(w) === true)
}

function shown(n: c.GraphNode, { running, resources, remotes, external }: Filters) {
  // A remote without a ready check may well answer, so it counts as running.
  const answers = live(n.status) || n.status === c.UnitRemote

  const place = placeOf(n)?.kind

  return (
    (running !== true || answers) &&
    (resources !== false || n.kind !== "resource") &&
    (remotes !== false || place !== "remote") &&
    (external !== false || place !== "external")
  )
}
