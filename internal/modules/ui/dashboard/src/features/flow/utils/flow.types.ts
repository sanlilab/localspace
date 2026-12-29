import type * as c from "@/types/api"

/** Placed is a unit with the workspace or shared instance that it belongs to. */
export interface Placed {
  node: c.GraphNode
  group: c.GraphGroup
}
