import { formatBytes, formatCPU, useUsage } from "@/lib/usage"
import { Sparkline } from "@/components/sparkline"
import { Stat } from "@/features/workspaces/components/usage-cards"
import { chartTop } from "@/features/workspaces/components/usage-cell"
import type { Unit } from "@/features/workspaces/components/unit-tabs"

const peak = (values: number[]) => Math.max(0, ...values)
const mean = (values: number[]) => (values.length > 0 ? values.reduce((a, v) => a + v, 0) / values.length : 0)

/** UnitUsage is what the unit uses now and over the last two minutes. */
export function UnitUsage({ owner, unit }: { owner: string; unit: Unit }) {
  const usage = useUsage()
  const cpu = usage.unit(owner, unit.state.name, "cpu")
  const memory = usage.unit(owner, unit.state.name, "memory")
  const limit = usage.limit(owner, unit.state.name)

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <Stat
        label="CPU"
        metric="cpu"
        value={formatCPU(cpu.latest)}
        detail={`average ${formatCPU(mean(cpu.values))} · peak ${formatCPU(peak(cpu.values))} · 100% is one core`}
        chart={<Sparkline values={cpu.values} floor={chartTop(cpu)} width={220} height={48} />}
      />
      <Stat
        label="Memory"
        metric="memory"
        value={formatBytes(memory.latest)}
        detail={`peak ${formatBytes(peak(memory.values))}${limit === undefined ? "" : ` · limit ${formatBytes(limit)}`}`}
        chart={<Sparkline values={memory.values} floor={chartTop(memory)} width={220} height={48} />}
      />
    </div>
  )
}
