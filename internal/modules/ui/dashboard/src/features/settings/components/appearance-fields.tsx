import { useTheme } from "next-themes"

import { Segmented } from "@/components/segmented"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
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
      <Segmented aria-labelledby="theme" value={theme ?? "system"} options={themes} onValueChange={setTheme} />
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
      <Segmented aria-labelledby="text-size" value={size} options={textSizes} onValueChange={setTextSize} />
      <FieldDescription>Scales all text and spacing, on top of your browser&apos;s font size.</FieldDescription>
    </Field>
  )
}
