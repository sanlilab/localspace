import type { Placed } from "@/features/flow/utils/flow.types"
import * as c from "@/types/api"

/** internetID is the box around what runs elsewhere. */
export const internetID = "internet"

/** isOutside is a unit that answers elsewhere: not on this machine, and not as a service of another workspace here. */
export function isOutside({ remote }: c.GraphNode) {
  return remote !== undefined && !remote.workspace && remote.status !== c.UnitUnresolved
}

/**
 * apart takes what runs elsewhere out of the boxes of graph. Workspaces that use the same remote have one card for it.
 * A box with nothing left in it goes too.
 */
export function apart(graph: c.Graph): { graph: c.Graph; outside: Placed[] } {
  const outside = new Map<string, Placed>()
  const moved = new Map<string, string>()

  for (const group of graph.groups) {
    for (const node of group.nodes.filter((n) => isOutside(n))) {
      const id = `${internetID}#${node.name}#${node.remote?.url ?? ""}`
      moved.set(node.id, id)

      if (!outside.has(id)) {
        outside.set(id, { node: { ...node, id }, group })
      }
    }
  }

  const groups = graph.groups
    .map((g) => ({ ...g, nodes: g.nodes.filter((n) => !moved.has(n.id)) }))
    .filter((g) => g.nodes.length > 0)
  const links = graph.links.map((l) => ({ from: l.from, to: moved.get(l.to) ?? l.to }))

  return { graph: { ...graph, groups, links }, outside: [...outside.values()] }
}
