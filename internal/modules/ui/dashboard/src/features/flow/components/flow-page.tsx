import { useNavigate, useSearch } from "@tanstack/react-router"
import { BoxesIcon } from "lucide-react"
import { useMemo } from "react"

import { EmptyState } from "@/components/empty-state"
import { Spinner } from "@/components/ui/spinner"
import { useGraph, usePlaces } from "@/features/flow/api/get-graph"
import { FlowCanvas } from "@/features/flow/components/flow-canvas.block"
import { FlowEmpty } from "@/features/flow/components/flow-empty.block"
import { FlowPanel } from "@/features/flow/components/flow-panel.block"
import { FlowProblem } from "@/features/flow/components/flow-problem.block"
import { setFlowMotion, useFlowMotion } from "@/features/flow/stores/flow-motion.store"
import { setFlowPanel, useFlowPanel } from "@/features/flow/stores/flow-panel.store"
import { filtered, workspacesOf } from "@/features/flow/utils/filter.util"
import type { Filters } from "@/features/flow/utils/filters.types"
import { draw, planOf } from "@/features/flow/utils/layout"
import { useRootScale } from "@/stores/display-settings"

/** panelWidth is what the open panel covers at the right of the graph at the default text size, in pixels. */
const panelWidth = 272

/**
 * FlowPage draws what runs on this machine: each workspace and shared instance as a box, references as arrows. The
 * panel leaves parts out. While there is nothing to draw, or it fails, the page says so.
 */
export function FlowPage() {
  const scale = useRootScale()
  const motion = useFlowMotion()
  const open = useFlowPanel()
  const filters = useSearch({ from: "/flow" })
  const navigate = useNavigate({ from: "/flow" })
  const graph = useGraph()
  const shown = useMemo(() => graph.data && filtered(graph.data, filters), [graph.data, filters])
  const plan = useMemo(() => shown && planOf(shown, scale), [shown, scale])
  const empty = shown?.groups.length === 0
  const places = usePlaces(empty ? undefined : plan?.root, JSON.stringify([scale, filters]))
  const drawing = useMemo(() => plan && places.data && draw(plan, places.data.placed), [plan, places.data])
  const setFilters = (next: Filters) => void navigate({ search: next, replace: true })

  if (graph.data?.groups.length === 0) {
    return (
      <EmptyState icon={BoxesIcon} title="Nothing to draw yet">
        Create a workspace; its services and what they use appear here.
      </EmptyState>
    )
  }

  const content = () => {
    if (graph.error && !graph.data) {
      return <FlowProblem error={graph.error} onRetry={() => void graph.refetch()} />
    }

    if (graph.data && empty) {
      const stopped =
        filters.running !== false && filtered(graph.data, { ...filters, running: false }).groups.length > 0

      return (
        <FlowEmpty
          stopped={stopped}
          onShowStopped={() => {
            setFilters({ ...filters, running: false })
          }}
          onReset={() => {
            setFilters({})
          }}
        />
      )
    }

    if (places.error) {
      return <FlowProblem error={places.error} onRetry={() => void places.refetch()} />
    }

    return (
      <>
        {drawing && (
          // Another text size or filter remounts the canvas, so the view fits what it draws now.
          <FlowCanvas key={places.data?.view} drawing={drawing} covered={open ? panelWidth * scale : 0} />
        )}
        {(!drawing || places.isPlaceholderData) && (
          <output className="absolute top-4 left-4 flex items-center gap-2 rounded-lg bg-popover px-3 py-2 text-sm shadow-md ring-1 ring-foreground/10">
            <Spinner role="presentation" aria-label={undefined} /> Drawing the graph…
          </output>
        )}
      </>
    )
  }

  return (
    <div className="relative -m-4 h-[calc(100svh-5.5rem-1px)] md:-m-6 md:h-[calc(100svh-3.5rem-1px)]">
      {content()}
      {graph.data && (
        <div className="absolute top-4 right-4">
          <FlowPanel
            open={open}
            onOpen={setFlowPanel}
            filters={filters}
            onFilters={setFilters}
            workspaces={workspacesOf(graph.data)}
            motion={motion}
            onMotion={setFlowMotion}
          />
        </div>
      )}
    </div>
  )
}
