import type { ColumnSpec } from "@/components/data-table/data-table"
import { Sparkline } from "@/components/sparkline"
import { TableCell } from "@/components/ui/table"
import { metrics } from "@/features/workspaces/utils/metrics"
import { formatBytes, formatUsage, peak, reading, type Series, type UsageMetric } from "@/lib/usage"

/** floors are the lowest top a chart may have, so an idle unit draws a flat line, not its noise: 1% of a core, 1 MB. */
const floors: Record<UsageMetric, number> = { cpu: 1, memory: 1024 * 1024 }

/** chartTop is the top of a series' chart: a quarter above its peak, so a steady unit draws a level line below it. */
export function chartTop(s: Series) {
  return Math.max(peak(s.values) * 1.25, floors[s.metric])
}

/** UsageRow is what a row of a table with usage columns holds: the CPU and memory series of what it measures. */
export interface UsageRow {
  cpu: Series
  memory: Series
}

/** usageOf measures a row: series says what the row is, as the usage helpers take it. */
export function usageOf(series: (metric: UsageMetric) => Series): UsageRow {
  return { cpu: series("cpu"), memory: series("memory") }
}

/** usageColumns are the CPU and memory columns, which sort by the latest value and put units with none last. */
export function usageColumns<T>(of: (row: T) => UsageRow): ColumnSpec<T>[] {
  return [
    { id: "cpu", header: "CPU", sort: { by: "number", value: (r) => reading(of(r).cpu) } },
    { id: "memory", header: "Memory", sort: { by: "number", value: (r) => reading(of(r).memory) } },
  ]
}

/**
 * UsageCells are the CPU and memory cells of a table row: for each, a chart of the last samples and the latest value
 * in the metric's color, with the share of the total in its tooltip. A memoryLimit, the most the template lets the
 * unit use, shows after the memory value.
 */
export function UsageCells({ row, memoryLimit }: { row: UsageRow; memoryLimit?: number }) {
  return (
    <>
      <TableCell>
        <UsageCell series={row.cpu} />
      </TableCell>
      <TableCell>
        <UsageCell series={row.memory} limit={memoryLimit} />
      </TableCell>
    </>
  )
}

function UsageCell({ series, limit }: { series: Series; limit?: number }) {
  const share =
    series.total > 0 ? `${((series.latest / series.total) * 100).toFixed(1)}% of ${totalLabel(series)}` : undefined

  return (
    <div className="flex items-center gap-2" title={share}>
      <Sparkline values={series.values} floor={chartTop(series)} className={metrics[series.metric].text} />
      <span className={`${limit === undefined ? "w-14" : "w-32"} text-xs text-muted-foreground tabular-nums`}>
        {formatUsage(series.metric, series.latest)}
        {limit !== undefined && ` / ${formatBytes(limit)}`}
      </span>
    </div>
  )
}

function totalLabel(s: Series) {
  return s.metric === "cpu" ? `${String(s.total / 100)} cores` : formatBytes(s.total)
}
