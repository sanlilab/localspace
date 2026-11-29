import { Sparkline } from "@/components/sparkline"
import { TableCell } from "@/components/ui/table"
import { metrics } from "@/features/workspaces/utils/metrics"
import { formatBytes, formatUsage, peak, type Series, type UsageMetric } from "@/lib/usage"

/** floors are the lowest top a chart may have, so an idle unit draws a flat line, not its noise: 1% of a core, 1 MB. */
const floors: Record<UsageMetric, number> = { cpu: 1, memory: 1024 * 1024 }

/** chartTop is the top of a series' chart: a quarter above its peak, so a steady unit draws a level line below it. */
export function chartTop(s: Series) {
  return Math.max(peak(s.values) * 1.25, floors[s.metric])
}

/**
 * UsageCells are the CPU and memory columns of a table row: for each, a chart of the last samples and the latest value
 * in the metric's color, with the share of the total in its tooltip. series says what the row measures.
 */
export function UsageCells({ series }: { series: (metric: UsageMetric) => Series }) {
  return (
    <>
      <TableCell>
        <UsageCell series={series("cpu")} />
      </TableCell>
      <TableCell>
        <UsageCell series={series("memory")} />
      </TableCell>
    </>
  )
}

function UsageCell({ series }: { series: Series }) {
  const share =
    series.total > 0 ? `${((series.latest / series.total) * 100).toFixed(1)}% of ${totalLabel(series)}` : undefined

  return (
    <div className="flex items-center gap-2" title={share}>
      <Sparkline values={series.values} floor={chartTop(series)} className={metrics[series.metric].text} />
      <span className="w-14 text-xs text-muted-foreground tabular-nums">
        {formatUsage(series.metric, series.latest)}
      </span>
    </div>
  )
}

function totalLabel(s: Series) {
  return s.metric === "cpu" ? `${String(s.total / 100)} cores` : formatBytes(s.total)
}
