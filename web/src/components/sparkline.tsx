import { useId } from "react"

import { cn } from "@/lib/utils"

interface SparklineProps {
  values: number[]
  /** floor is the lowest top the chart may have, so noise near zero stays flat; the largest value sets it above. */
  floor?: number
  width?: number
  height?: number
  className?: string
}

/** Sparkline is a small area chart of the last samples in the current text color, its area fading downwards. */
export function Sparkline({ values, floor = 0.001, width = 80, height = 22, className }: SparklineProps) {
  const fade = useId()
  const top = Math.max(...values, floor)
  const step = values.length > 1 ? width / (values.length - 1) : width
  const points = values.map(
    (v, i) => `${(i * step).toFixed(1)},${(height - 1 - (Math.min(v, top) / top) * (height - 2)).toFixed(1)}`
  )
  const line = values.length > 0 ? `M${points.join("L")}` : ""

  return (
    <svg
      viewBox={`0 0 ${String(width)} ${String(height)}`}
      width={width}
      height={height}
      className={cn("shrink-0 overflow-visible", className)}
      aria-hidden
    >
      <defs>
        <linearGradient id={fade} x1="0" x2="0" y1="0" y2="1">
          <stop offset="0%" stopColor="currentColor" stopOpacity={0.35} />
          <stop offset="100%" stopColor="currentColor" stopOpacity={0.02} />
        </linearGradient>
      </defs>
      {line && (
        <>
          <path d={`${line}L${String(width)},${String(height)}L0,${String(height)}Z`} fill={`url(#${fade})`} />
          <path d={line} fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinejoin="round" />
        </>
      )}
    </svg>
  )
}

/** UsageBar is a thin bar of value against max in tone, amber past 80% and red past 95%. */
export function UsageBar({ value, max, tone = "bg-violet-500" }: { value: number; max: number; tone?: string }) {
  const share = max > 0 ? Math.min(1, value / max) : 0
  const fill = share > 0.95 ? "bg-red-500" : share > 0.8 ? "bg-amber-500" : tone

  return (
    <div className="h-1.5 w-20 shrink-0 overflow-hidden rounded-full bg-muted">
      <div className={cn("h-full rounded-full", fill)} style={{ width: `${String(share * 100)}%` }} />
    </div>
  )
}
