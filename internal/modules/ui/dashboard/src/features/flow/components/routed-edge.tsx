import { BaseEdge, type Edge, type EdgeProps } from "@xyflow/react"

import { useFlowMotion } from "@/features/flow/stores/flow-motion.store"
import { linkColors, routePath, type LinkData } from "@/features/flow/utils/layout"

/**
 * RoutedEdge draws a link along the route ELK found, in its tone, with a dot running along it while both ends answer,
 * unless the dots are off.
 */
function RoutedEdge({ id, data, markerStart, markerEnd }: EdgeProps<Edge<LinkData>>) {
  const motion = useFlowMotion()
  const path = routePath(data?.points ?? [])
  const color = linkColors[data?.tone ?? "call"]

  return (
    <>
      <BaseEdge
        id={id}
        path={path}
        markerStart={markerStart}
        markerEnd={markerEnd}
        style={{
          stroke: color,
          strokeWidth: data?.strong === true ? 2.5 : 1.5,
          // As wide on the screen at every zoom, so the lines of a large graph stay visible.
          vectorEffect: "non-scaling-stroke",
          opacity: data?.faded === true ? 0.05 : 1,
          transition: "opacity 150ms",
        }}
      />
      {motion && data?.flowing === true && data.faded !== true && (
        <circle r={3.5} fill={color}>
          <animateMotion dur="2.4s" repeatCount="indefinite" path={path} />
        </circle>
      )}
    </>
  )
}

export const edgeTypes = { routed: RoutedEdge }
