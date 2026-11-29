import type { ComponentProps, ReactNode } from "react"

import { cn } from "@/lib/utils"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

/**
 * Segmented is a row of toggles of which exactly one is chosen. A click on the chosen one, which a toggle group takes
 * as unselecting it, changes nothing; so does a value that is none of the options, as "" is.
 */
export function Segmented<T extends string>({
  value,
  options,
  onValueChange,
  itemClassName,
  ...props
}: Omit<ComponentProps<typeof ToggleGroup>, "type" | "variant" | "value" | "defaultValue" | "onValueChange"> & {
  value: string
  options: { value: T; label: ReactNode; className?: string }[]
  onValueChange: (value: T) => void
  /** itemClassName goes to every option, before the option's own. */
  itemClassName?: string
}) {
  return (
    <ToggleGroup
      {...props}
      type="single"
      variant="outline"
      value={value}
      onValueChange={(v) => {
        const picked = options.find((o) => o.value === v)
        if (picked) {
          onValueChange(picked.value)
        }
      }}
    >
      {options.map((o) => (
        <ToggleGroupItem key={o.value} value={o.value} className={cn(itemClassName, o.className)}>
          {o.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}
