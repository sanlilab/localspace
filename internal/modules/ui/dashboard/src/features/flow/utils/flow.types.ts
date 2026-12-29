import type * as c from "@/types/api"

/** Placed is a unit with the workspace or shared instance that it belongs to. */
export interface Placed {
  node: c.GraphNode
  group: c.GraphGroup
}

/** Place is where units run that are not on this machine: a remote, by its name, or outside the system. */
export interface Place {
  kind: "remote" | "external"
  name: string
}

/** Outside is a place and the units of one workspace there. */
export interface Outside {
  id: string
  place: Place
  units: c.GraphNode[]
}
