import { cn } from "@/lib/utils"

interface SparklineProps {
  values: number[]
  /** floor is the lowest top the chart may have, so noise near zero stays flat; the largest value sets it above. */
  floor?: number
  width?: number
  height?: number
  className?: string
}

/** Sparkline is a small area chart of the last samples, drawn in the current text color. */
export function Sparkline({
  values,
  floor = 0.001,
  width = 80,
  height = 22,
  className,
}: SparklineProps) {
  const top = Math.max(...values, floor)
  const step = values.length > 1 ? width / (values.length - 1) : width
  const points = values.map(
    (v, i) =>
      `${(i * step).toFixed(1)},${(height - 1 - (Math.min(v, top) / top) * (height - 2)).toFixed(1)}`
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
      {line && (
        <>
          <path
            d={`${line}L${String(width)},${String(height)}L0,${String(height)}Z`}
            fill="currentColor"
            opacity={0.12}
          />
          <path
            d={line}
            fill="none"
            stroke="currentColor"
            strokeWidth={1.5}
            strokeLinejoin="round"
          />
        </>
      )}
    </svg>
  )
}

/** UsageBar is a thin bar of value against max, amber once it passes 80%. */
export function UsageBar({ value, max }: { value: number; max: number }) {
  const share = max > 0 ? Math.min(1, value / max) : 0

  return (
    <div className="h-1.5 w-20 shrink-0 overflow-hidden rounded-full bg-muted">
      <div
        className={cn(
          "h-full rounded-full",
          share > 0.8 ? "bg-amber-500" : "bg-primary"
        )}
        style={{ width: `${String(share * 100)}%` }}
      />
    </div>
  )
}
