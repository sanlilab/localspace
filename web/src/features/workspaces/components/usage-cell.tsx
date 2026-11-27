import { formatBytes, formatUsage, type Series, type UsageMetric } from "@/lib/usage"
import { metrics } from "@/features/workspaces/utils/metrics"
import { Sparkline } from "@/components/sparkline"

/** floors are the lowest top a chart may have, so an idle unit draws a flat line, not its noise: 1% of a core, 1 MB. */
const floors: Record<UsageMetric, number> = { cpu: 1, memory: 1024 * 1024 }

/** chartTop is the top of a series' chart: a quarter above its peak, so a steady unit draws a level line below it. */
export function chartTop(s: Series) {
  return Math.max(Math.max(0, ...s.values) * 1.25, floors[s.metric])
}

/**
 * UsageCell is a usage column of a table row, CPU or memory alike: a chart of the last samples and the latest value in
 * the metric's color, with the share of the total in its tooltip.
 */
export function UsageCell({ series }: { series: Series }) {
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
