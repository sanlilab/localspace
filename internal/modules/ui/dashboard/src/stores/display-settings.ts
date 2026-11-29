import { createStore, useStore } from "@/lib/store"

/**
 * TextSize scales every text of the dashboard. Sizes are shares of the browser's own font size, never pixels, so the
 * size someone set in their browser or system still counts and each step builds on it (WCAG 1.4.4).
 */
export type TextSize = "small" | "medium" | "large" | "x-large"

export const textSizes: { value: TextSize; label: string; scale: string }[] = [
  { value: "small", label: "Small", scale: "87.5%" },
  { value: "medium", label: "Medium", scale: "100%" },
  { value: "large", label: "Large", scale: "112.5%" },
  { value: "x-large", label: "X-Large", scale: "125%" },
]

const store = createStore(
  "lo.display",
  (stored) => textSizes.find((s) => s.value === stored)?.value ?? "medium",
  (size) => size
)

/** applyTextSize sizes the root element, which every rem in the dashboard follows. */
export function applyTextSize(size: TextSize = store.get()) {
  document.documentElement.style.fontSize = textSizes.find((s) => s.value === size)?.scale ?? "100%"
}

/** setTextSize keeps the text size in this browser and applies it. */
export function setTextSize(size: TextSize) {
  store.set(size)
  applyTextSize(size)
}

/** useTextSize is the chosen text size, following changes. */
export function useTextSize() {
  return useStore(store)
}

/**
 * useRootScale is the root font size over 16 px: the text size chosen here on top of the browser's own. Drawings sized
 * in pixels, such as the flow's layout, multiply by it to grow with the text.
 */
export function useRootScale() {
  useTextSize()

  // Computed font sizes are always in px, such as "18px".
  return Number(getComputedStyle(document.documentElement).fontSize.replace("px", "")) / 16
}
