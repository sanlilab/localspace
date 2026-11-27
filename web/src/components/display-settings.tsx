import { Settings2Icon } from "lucide-react"
import { useTheme } from "next-themes"
import { useSyncExternalStore } from "react"

import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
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

/** DisplaySettingsButton opens the dashboard's display settings, which this browser keeps: theme and text size. */
export function DisplaySettingsButton() {
  const size = useSyncExternalStore(subscribe, () => current)
  const { theme, setTheme } = useTheme()

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="Display settings">
          <Settings2Icon />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="flex w-80 flex-col gap-4">
        <div className="flex flex-col gap-2">
          <Label id="theme">Theme</Label>
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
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
        </div>
        <div className="flex flex-col gap-2">
          <Label id="text-size">Text size</Label>
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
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
          <p className="text-xs text-muted-foreground">
            Scales all text and spacing, on top of your browser&apos;s font size.
          </p>
        </div>
      </PopoverContent>
    </Popover>
  )
}
