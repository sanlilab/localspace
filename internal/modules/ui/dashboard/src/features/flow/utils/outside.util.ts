import type { Outside, Place } from "@/features/flow/utils/flow.types"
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

/** outsideOf gathers the units of a workspace that run elsewhere by place, the remotes before the external parts. */
export function outsideOf(nodes: c.GraphNode[]): Outside[] {
  const places = new Map<string, Outside>()

  for (const node of nodes) {
    const place = placeOf(node)
    if (place) {
      const id = `${place.kind}:${place.name}`
      places.set(id, { id, place, units: [...(places.get(id)?.units ?? []), node] })
    }
  }

  return [...places.values()].toSorted((a, b) => b.place.kind.localeCompare(a.place.kind))
}

/** remotesOf are the names of the remotes that each unit links to, by the unit's ID. */
export function remotesOf(graph: c.Graph): Map<string, string[]> {
  const places = new Map(graph.groups.flatMap((g) => g.nodes.map((n) => [n.id, placeOf(n)])))
  const out = new Map<string, string[]>()

  for (const l of graph.links) {
    const place = places.get(l.to)
    const known = out.get(l.from) ?? []
    if (place?.kind === "remote" && !known.includes(place.name)) {
      out.set(l.from, [...known, place.name])
    }
  }

  return out
}
