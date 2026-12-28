import type { LucideIcon } from "lucide-react"

import { toneClass, type Tone } from "@/components/tone-tag"
import { cn } from "cn"

interface CountProps {
  icon: LucideIcon
  tone: Exclude<Tone, "ok">
  value: number
  label: string
}

/** Count is one of the totals at the top of a page, in a tinted tile with its icon. */
export function Count({ icon: Icon, tone, value, label }: CountProps) {
  return (
    <div className={cn("flex items-center gap-2 rounded-lg border px-2.5 py-2", toneClass[tone])}>
      <Icon className="size-4 shrink-0" />
      <div className="flex flex-col leading-tight">
        <span className="text-base font-semibold tabular-nums">{value}</span>
        <span className="text-xs opacity-80">{label}</span>
      </div>
    </div>
  )
}
