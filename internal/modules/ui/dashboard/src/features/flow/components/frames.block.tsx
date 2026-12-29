import type { Node, NodeProps } from "@xyflow/react"

import type { GroupData, PlaceData, ServerData } from "@/features/flow/utils/layout"
import { cn } from "cn"

/** LaneFrame is the services or the resources half of a box. */
function LaneFrame() {
  return <div className="size-full rounded-lg border border-dashed border-foreground/15 bg-background/60" />
}

/** ServerFrame is the server some resources live on: a resource's own instance, or one server holding a database each. */
function ServerFrame({ data }: NodeProps<Node<ServerData>>) {
  return (
    <div
      className={cn(
        "size-full rounded-lg border",
        data.shared ? "border-violet-500/50 bg-violet-500/5" : "border-dashed border-foreground/15"
      )}
    />
  )
}

/** GroupBox is a workspace's box, or a shared instance's. */
function GroupBox({ data }: NodeProps<Node<GroupData>>) {
  return (
    <div
      className={cn(
        "size-full rounded-xl border-2",
        data.group.kind === "shared"
          ? "border-dashed border-emerald-500/50 bg-emerald-500/5"
          : "border-indigo-500/40 bg-indigo-500/5 dark:bg-indigo-500/10"
      )}
    />
  )
}

/** PlaceFrame is the lane around what runs on one remote, such as staging, or around the external parts. */
function PlaceFrame({ data }: NodeProps<Node<PlaceData>>) {
  return (
    <div
      className={cn(
        "size-full rounded-lg border border-dashed",
        data.place.kind === "remote" ? "border-pink-500/40 bg-pink-500/5" : "border-slate-500/40 bg-slate-500/5"
      )}
    />
  )
}

// "box", not React Flow's built-in "group", which draws its own frame around ours.
export const frameTypes = { box: GroupBox, lane: LaneFrame, place: PlaceFrame, server: ServerFrame }
