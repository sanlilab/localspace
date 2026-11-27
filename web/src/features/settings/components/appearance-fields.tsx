import { useTheme } from "next-themes"

import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { setTextSize, textSizes, useTextSize } from "@/stores/display-settings"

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
  const size = useTextSize()

  return (
    <Field>
      <FieldLabel id="text-size">Text size</FieldLabel>
      <ToggleGroup
        type="single"
        variant="outline"
        aria-labelledby="text-size"
        value={size}
        onValueChange={(v) => {
          const picked = textSizes.find((s) => s.value === v)
          if (picked) {
            setTextSize(picked.value)
          }
        }}
      >
        {textSizes.map((s) => (
          <ToggleGroupItem key={s.value} value={s.value}>
            {s.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <FieldDescription>Scales all text and spacing, on top of your browser&apos;s font size.</FieldDescription>
    </Field>
  )
}
