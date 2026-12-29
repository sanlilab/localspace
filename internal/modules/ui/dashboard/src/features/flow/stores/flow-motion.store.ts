import { createStore, useStore } from "@/lib/store"

// Until someone chooses, the dots move unless the system asks for less motion.
const store = createStore(
  "lo.flow.motion",
  (stored) => (stored === null ? !window.matchMedia("(prefers-reduced-motion: reduce)").matches : stored === "on"),
  (on) => (on ? "on" : "off")
)

/** setFlowMotion keeps in this browser whether dots move along the arrows of the flow page. */
export const setFlowMotion = store.set

/** useFlowMotion is whether dots move along the arrows, following changes. */
export function useFlowMotion() {
  return useStore(store)
}
