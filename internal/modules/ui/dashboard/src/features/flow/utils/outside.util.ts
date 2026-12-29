import type { Outside, Place, Placed } from "@/features/flow/utils/flow.types"
import * as c from "@/types/api"

/** fromRemote is how the source of an external part starts when it is one of the template's remotes. */
const fromRemote = "remote:"

/** byURL is the place of a unit of ours whose address someone entered, so no remote names it. */
const byURL = "Remote URL"

/**
 * placeOf is where a unit runs when that is not this machine. A service or resource of the template that uses a remote
 * is on that remote, such as staging, and so is an external part that a named source reaches. Any other external part
 * is external. A service of another workspace runs here, and a part without a source runs nowhere.
 */
export function placeOf({ kind, remote }: c.GraphNode): Place | undefined {
  if (!remote || remote.workspace || remote.status === c.UnitUnresolved) {
    return undefined
  }

  if (kind !== c.NodeRemote) {
    return { kind: "remote", name: remote.name ?? byURL }
  }

  return remote.source?.startsWith(fromRemote) === true
    ? { kind: "remote", name: remote.source.slice(fromRemote.length) }
    : { kind: "external", name: "External" }
}

/**
 * apart takes what runs elsewhere out of the boxes of graph, and gathers it by place. Workspaces that use the same
 * address have one card for it. A box with nothing left in it goes too.
 */
export function apart(graph: c.Graph): { graph: c.Graph; outside: Outside[] } {
  const places = new Map<string, Outside>()
  const moved = new Map<string, string>()

  for (const group of graph.groups) {
    for (const node of group.nodes) {
      const place = placeOf(node)
      if (!place) {
        continue
      }

      const at = `${place.kind}:${place.name}`
      const id = `${at}#${node.name}#${node.remote?.url ?? ""}`
      const { units } = places.get(at) ?? { units: [] as Placed[] }
      moved.set(node.id, id)
      places.set(at, {
        id: at,
        place,
        units: units.some((u) => u.node.id === id) ? units : [...units, { node: { ...node, id }, group }],
      })
    }
  }

  const groups = graph.groups
    .map((g) => ({ ...g, nodes: g.nodes.filter((n) => !moved.has(n.id)) }))
    .filter((g) => g.nodes.length > 0)
  const links = graph.links.map((l) => ({ from: l.from, to: moved.get(l.to) ?? l.to }))

  return { graph: { ...graph, groups, links }, outside: [...places.values()] }
}

/** remotesOf are the names of the remotes that each unit links to, by the unit's ID. */
export function remotesOf(links: c.GraphLink[], outside: Outside[]): Map<string, string[]> {
  const names = new Map(
    outside.flatMap((o) => (o.place.kind === "remote" ? o.units.map((u) => [u.node.id, o.place.name] as const) : []))
  )
  const out = new Map<string, string[]>()

  for (const l of links) {
    const name = names.get(l.to)
    const known = out.get(l.from) ?? []
    if (name !== undefined && !known.includes(name)) {
      out.set(l.from, [...known, name])
    }
  }

  return out
}
