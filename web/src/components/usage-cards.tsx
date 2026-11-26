import type { ReactNode } from "react"

import type * as c from "@/api/contract"
import { formatBytes, formatCPU, useUsage, type Series } from "@/api/usage"
import { Sparkline, UsageBar } from "@/components/sparkline"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"

interface StatProps {
  label: string
  value: ReactNode
  detail: ReactNode
  chart?: ReactNode
}

/** Stat is one number with a line of context and an optional chart. */
export function Stat({ label, value, detail, chart }: StatProps) {
  return (
    <Card size="sm">
      <CardContent className="flex flex-col gap-2">
        <span className="text-xs text-muted-foreground">{label}</span>
        <div className="flex items-end justify-between gap-3">
          <div className="flex min-w-0 flex-col">
            <span className="text-2xl font-semibold tabular-nums">{value}</span>
            <span className="truncate text-xs text-muted-foreground">
              {detail}
            </span>
          </div>
          {chart}
        </div>
      </CardContent>
    </Card>
  )
}

/** CPUCell and MemoryCell are the usage columns of a table row. */
export function CPUCell({ series }: { series: Series }) {
  return (
    <div className="flex items-center gap-2">
      <Sparkline values={series.values} floor={cpuFloor} />
      <span className="w-12 text-xs text-muted-foreground tabular-nums">
        {formatCPU(series.latest)}
      </span>
    </div>
  )
}

/** CPU charts top out at no less than 1% of a core, so an idle service draws a flat line, not its noise. */
const cpuFloor = 1

export function MemoryCell({ series, max }: { series: Series; max: number }) {
  return (
    <div className="flex items-center gap-2">
      <UsageBar value={series.latest} max={max} />
      <span className="text-xs text-muted-foreground tabular-nums">
        {formatBytes(series.latest)}
      </span>
    </div>
  )
}

const live = (s: string) => s === "running" || s === "ready"

/** UsageOverview is the machine at a glance: what every workspace uses, the container VM, and what runs. */
export function UsageOverview({
  workspaces,
  shared,
}: {
  workspaces: c.Workspace[]
  shared: c.SharedInstance[]
}) {
  const usage = useUsage()
  const owners = [...workspaces.map((w) => w.id), ...shared.map((s) => s.id)]
  const cpu = usage.owners(owners, "cpu")
  const memory = usage.owners(owners, "memory")
  const host = usage.latest?.host
  const vm = usage.latest?.engines.find((e) => e.capacity.memory > 0)

  const units = [
    ...workspaces.flatMap((w) => [
      ...w.services.filter((s) => !s.shared),
      ...w.resources,
    ]),
    ...shared.map((s) => ({
      status: s.status === "up" ? "running" : s.status,
    })),
  ]
  const failed = units.filter((u) => u.status === "failed").length

  if (host === undefined) {
    return (
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-24" />
        ))}
      </div>
    )
  }

  return (
    <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
      <Stat
        label="CPU, every workspace"
        value={formatCPU(cpu.latest)}
        detail={`of ${String(host.cpus)} cores · machine ${formatCPU(host.cpu)}`}
        chart={
          <Sparkline
            values={cpu.values}
            floor={cpuFloor}
            width={90}
            height={32}
          />
        }
      />
      <Stat
        label="Memory, every workspace"
        value={formatBytes(memory.latest)}
        detail={`machine ${formatBytes(host.memory)} of ${formatBytes(host.memoryTotal)}`}
        chart={<Sparkline values={memory.values} width={90} height={32} />}
      />
      {vm ? (
        <Stat
          label="Container VM"
          value={formatBytes(vm.memory)}
          detail={`of ${formatBytes(vm.capacity.memory)} · ${String(vm.capacity.cpus)} CPUs`}
          chart={<UsageBar value={vm.memory} max={vm.capacity.memory} />}
        />
      ) : (
        <Stat label="Containers" value="—" detail="no container runs now" />
      )}
      <Stat
        label="Running"
        value={units.filter((u) => live(u.status)).length}
        detail={`of ${String(units.length)} services and resources${failed > 0 ? ` · ${String(failed)} failed` : ""}`}
      />
    </div>
  )
}

/** WorkspaceUsage is what one workspace's own units use; shared instances count once, on the overview. */
export function WorkspaceUsage({ workspace: w }: { workspace: c.Workspace }) {
  const usage = useUsage()
  const cpu = usage.owners([w.id], "cpu")
  const memory = usage.owners([w.id], "memory")
  const own = [...w.services.filter((s) => !s.shared), ...w.resources]
  const shared = w.services.filter((s) => s.shared).length

  return (
    <div className="grid grid-cols-3 gap-4">
      <Stat
        label="CPU"
        value={formatCPU(cpu.latest)}
        detail={
          shared > 0 ? "own units; shared instances not included" : "own units"
        }
        chart={
          <Sparkline
            values={cpu.values}
            floor={cpuFloor}
            width={110}
            height={32}
          />
        }
      />
      <Stat
        label="Memory"
        value={formatBytes(memory.latest)}
        detail={
          usage.latest
            ? `machine ${formatBytes(usage.latest.host.memory)} of ${formatBytes(usage.latest.host.memoryTotal)}`
            : "measuring"
        }
        chart={<Sparkline values={memory.values} width={110} height={32} />}
      />
      <Stat
        label="Running"
        value={own.filter((u) => live(u.status)).length}
        detail={`of ${String(own.length)} services and resources${shared > 0 ? ` · ${String(shared)} shared` : ""}`}
      />
    </div>
  )
}
