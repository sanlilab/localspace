import { useSyncExternalStore } from "react"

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

const key = "lo.display"
const listeners = new Set<() => void>()
let current = read()

function read(): TextSize {
  const stored = localStorage.getItem(key)

  return textSizes.find((s) => s.value === stored)?.value ?? "medium"
}

/** applyTextSize sizes the root element, which every rem in the dashboard follows. */
export function applyTextSize(size: TextSize = current) {
  document.documentElement.style.fontSize = textSizes.find((s) => s.value === size)?.scale ?? "100%"
}

/** setTextSize keeps the text size in this browser and applies it. */
export function setTextSize(size: TextSize) {
  current = size
  localStorage.setItem(key, size)
  applyTextSize(size)
  for (const l of listeners) {
    l()
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener)

  return () => {
    listeners.delete(listener)
  }
}

/** useTextSize is the chosen text size, following changes. */
export function useTextSize() {
  return useSyncExternalStore(subscribe, () => current)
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
