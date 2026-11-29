import type * as c from "@/types/api"
import { TableCell } from "@/components/ui/table"
import { formatBytes } from "@/lib/usage"

/**
 * AverageCell is the average one service, resource or repo of a template uses of a measure, with its peak and the
 * samples behind it on hover; empty when nothing was recorded for it.
 */
export function AverageCell({ usage, unit, kind }: { usage: c.TemplateUsage; unit: string; kind: string }) {
  const a = usage.units.find((u) => u.unit === unit && u.kind === kind)

  return (
    <TableCell
      className="text-muted-foreground tabular-nums"
      title={a && `peak ${formatBytes(a.peak)} in ${String(a.samples)} ${a.samples === 1 ? "sample" : "samples"}`}
    >
      {a && formatBytes(a.average)}
    </TableCell>
  )
}
