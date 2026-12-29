import type * as c from "@/types/api"

/** Line is a link that the page draws: one for two units that reach each other, marked both. */
export type Line = c.GraphLink & { both: boolean }

/**
 * direct is graph with each external part that reaches a service on the page replaced by that service: what uses the
 * part links to the service itself. A part that reaches anything else keeps its card, which says where it goes.
 */
export function direct(graph: c.Graph): c.Graph {
  const ids = new Set(graph.groups.flatMap((g) => g.nodes.map((n) => n.id)))
  const reached = new Map<string, string>()

  for (const n of graph.groups.flatMap((g) => g.nodes)) {
    const to = n.remote?.workspace ? `${n.remote.workspace}/${n.remote.service ?? ""}` : ""
    if (ids.has(to)) {
      reached.set(n.id, to)
    }
  }

  return {
    ...graph,
    // A box with nothing left in it has no size to draw.
    groups: graph.groups
      .map((g) => ({ ...g, nodes: g.nodes.filter((n) => !reached.has(n.id)) }))
      .filter((g) => g.nodes.length > 0),
    links: graph.links.map((l) => ({ from: l.from, to: reached.get(l.to) ?? l.to })),
  }
}

/**
 * linesOf keeps one link of each pair of units that reach each other. Two opposite links would make ELK turn one around
 * and route it back up through the box; one line with two arrowheads reads plainly.
 */
export function linesOf(links: c.GraphLink[]): Line[] {
  const byEnds = new Map(links.map((l) => [`${l.from}\n${l.to}`, l]))

  return [...byEnds.values()].flatMap((l) => {
    const both = byEnds.has(`${l.to}\n${l.from}`)

    return both && l.from > l.to ? [] : [{ ...l, both }]
  })
}
