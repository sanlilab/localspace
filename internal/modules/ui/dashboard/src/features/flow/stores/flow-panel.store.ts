import { createStore, useStore } from "@/lib/store"

// Until someone chooses, the panel is open where it leaves room for the graph.
const store = createStore(
  "lo.flow.panel",
  (stored) => (stored === null ? window.matchMedia("(min-width: 48rem)").matches : stored === "open"),
  (open) => (open ? "open" : "closed")
)

/** setFlowPanel keeps in this browser whether the panel of the flow page is open. */
export const setFlowPanel = store.set

/** useFlowPanel is whether the panel is open, following changes. */
export function useFlowPanel() {
  return useStore(store)
}
