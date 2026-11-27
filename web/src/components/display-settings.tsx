import { useTheme } from "next-themes"
import { useSyncExternalStore } from "react"

import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

/**
 * TextSize scales every text of the dashboard. Sizes are shares of the browser's own font size, never pixels, so the
 * size someone set in their browser or system still counts and each step builds on it (WCAG 1.4.4).
 */
export type TextSize = "small" | "medium" | "large" | "x-large"

const sizes: { value: TextSize; label: string; scale: string }[] = [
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

  return sizes.find((s) => s.value === stored)?.value ?? "medium"
}

/** applyTextSize sizes the root element, which every rem in the dashboard follows. */
export function applyTextSize(size: TextSize = current) {
  document.documentElement.style.fontSize = sizes.find((s) => s.value === size)?.scale ?? "100%"
}

function update(size: TextSize) {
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

/**
 * useRootScale is the root font size over 16 px: the text size chosen here on top of the browser's own. Drawings sized
 * in pixels, such as the flow's layout, multiply by it to grow with the text.
 */
export function useRootScale() {
  useSyncExternalStore(subscribe, () => current)

  // Computed font sizes are always in px, such as "18px".
  return Number(getComputedStyle(document.documentElement).fontSize.replace("px", "")) / 16
}

const themes = [
  { value: "system", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
]

/** ThemeField picks the dashboard's theme; this browser keeps it. */
export function ThemeField() {
  const { theme, setTheme } = useTheme()

  return (
    <Field>
      <FieldLabel id="theme">Theme</FieldLabel>
      <ToggleGroup
        type="single"
        variant="outline"
        aria-labelledby="theme"
        value={theme ?? "system"}
        onValueChange={(v) => {
          // A click on the chosen item unselects it; keep the theme instead.
          if (v !== "") {
            setTheme(v)
          }
        }}
      >
        {themes.map((t) => (
          <ToggleGroupItem key={t.value} value={t.value}>
            {t.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <FieldDescription>System follows your computer&apos;s light or dark appearance.</FieldDescription>
    </Field>
  )
}

/** TextSizeField picks the dashboard's text size; this browser keeps it. */
export function TextSizeField() {
  const size = useSyncExternalStore(subscribe, () => current)

  return (
    <Field>
      <FieldLabel id="text-size">Text size</FieldLabel>
      <ToggleGroup
        type="single"
        variant="outline"
        aria-labelledby="text-size"
        value={size}
        onValueChange={(v) => {
          const picked = sizes.find((s) => s.value === v)
          if (picked) {
            update(picked.value)
          }
        }}
      >
        {sizes.map((s) => (
          <ToggleGroupItem key={s.value} value={s.value}>
            {s.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <FieldDescription>Scales all text and spacing, on top of your browser&apos;s font size.</FieldDescription>
    </Field>
  )
}
