import type { ReactNode } from "react"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { sampleHost } from "@/lib/samples"
import { formatBytes, formatCPU, useUsage } from "@/lib/usage"
import { metrics, type Metric } from "@/features/workspaces/utils/metrics"
import { Sparkline, UsageBar } from "@/components/sparkline"
import { Card, CardContent } from "@/components/ui/card"
import { chartTop } from "@/features/workspaces/components/usage-cell"
import { signalText, type Signal } from "@/components/tone-tag"
import { cn } from "cn"

interface StatProps {
  label: string
  metric: Metric
  value: ReactNode
  detail: ReactNode
  chart?: ReactNode
  /** valueClass colors the number, such as a count of running units that falls short. */
  valueClass?: string
}

/** Stat is one number with a line of context and an optional chart, in its metric's icon and color. */
export function Stat({ label, metric, value, detail, chart, valueClass }: StatProps) {
  const m = metrics[metric]

  return (
    <Card size="sm">
      <CardContent className="flex flex-col gap-2">
        <span className="flex items-center gap-2 text-xs text-muted-foreground">
          <span className={cn("flex size-6 items-center justify-center rounded-md", m.chip)}>
            <m.icon className="size-3.5" />
          </span>
          {label}
        </span>
        <div className="flex items-end justify-between gap-3">
          <div className="flex min-w-0 flex-col">
            <span className={cn("text-2xl font-semibold whitespace-nowrap tabular-nums", valueClass)}>{value}</span>
            <span className="truncate text-xs text-muted-foreground">{detail}</span>
          </div>
          <div className={m.text}>{chart}</div>
        </div>
      </CardContent>
    </Card>
  )
}

const live = (s: string) => s === "running" || s === "ready"

/**
 * runsItself says whether a resource is a unit that starts and stops with its workspace. A volume holds data, and a
 * resource with database isolation is a database on a server that workspaces share, so it stays ready while its
 * workspace is down; the Running counts leave both out.
 */
const runsItself = (r: c.ResourceState) => r.kind !== "volume" && r.isolation !== "database"

/**
 * countUnits counts the units that run and those that failed. valueClass colors the count of running units: green when
 * all run, amber when some do not, red on a failure.
 */
function countUnits(units: { status: string }[]) {
  const running = units.filter((u) => live(u.status)).length
  const failed = units.filter((u) => u.status === "failed").length
  let signal: Signal = running === units.length ? "ok" : "amber"
  if (failed > 0) {
    signal = "bad"
  }

  return { running, failed, valueClass: signalText[signal] }
}

/** UsageOverview is the machine at a glance: what every workspace uses, the container VM, and what runs. */
export function UsageOverview({ workspaces, shared }: { workspaces: c.Workspace[]; shared: c.SharedInstance[] }) {
  const usage = useUsage()
  const owners = [...workspaces.map((w) => w.id), ...shared.map((s) => s.id)]
  const cpu = usage.owners(owners, "cpu")
  const memory = usage.owners(owners, "memory")
  // Until the first sample arrives, the cards render from a sample, unseen under the skeleton.
  const loading = usage.latest === undefined
  const host = usage.latest?.host ?? sampleHost
  const vm = usage.latest?.engines.find((e) => e.capacity.memory > 0)

  const units = [
    ...workspaces.flatMap((w) => [...w.services.filter((s) => !s.shared), ...w.resources.filter(runsItself)]),
    ...shared.map((s) => ({
      status: s.status === "up" ? "running" : s.status,
    })),
  ]
  const { running, failed, valueClass } = countUnits(units)

  return (
    <Skeleton loading={loading} label="Measuring usage">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat
          label="CPU, every workspace"
          metric="cpu"
          value={formatCPU(cpu.latest)}
          detail={`of ${String(host.cpus)} cores · machine ${formatCPU(host.cpu)}`}
          chart={<Sparkline values={cpu.values} floor={chartTop(cpu)} width={90} height={32} />}
        />
        <Stat
          label="Memory, every workspace"
          metric="memory"
          value={formatBytes(memory.latest)}
          detail={`machine ${formatBytes(host.memory)} of ${formatBytes(host.memoryTotal)}`}
          chart={<Sparkline values={memory.values} floor={chartTop(memory)} width={90} height={32} />}
        />
        {vm ? (
          <Stat
            label="Container VM"
            metric="vm"
            value={formatBytes(vm.memory)}
            detail={`of ${formatBytes(vm.capacity.memory)} · ${String(vm.capacity.cpus)} CPUs`}
            chart={<UsageBar value={vm.memory} max={vm.capacity.memory} tone={metrics.vm.bar} />}
          />
        ) : (
          <Stat label="Containers" metric="vm" value="—" detail="no container runs now" />
        )}
        <Stat
          label="Running"
          metric="running"
          value={running}
          valueClass={valueClass}
          detail={`of ${String(units.length)} services and resources${failed > 0 ? ` · ${String(failed)} failed` : ""}`}
        />
      </div>
    </Skeleton>
  )
}

/** WorkspaceUsage is what one workspace's own units use; shared instances count once, on the overview. */
export function WorkspaceUsage({ workspace: w }: { workspace: c.Workspace }) {
  const usage = useUsage()
  const cpu = usage.owners([w.id], "cpu")
  const memory = usage.owners([w.id], "memory")
  const own = [...w.services.filter((s) => !s.shared), ...w.resources.filter(runsItself)]
  const shared = w.services.filter((s) => s.shared).length
  const { running, valueClass } = countUnits(own)

  return (
    <div className="grid gap-4 sm:grid-cols-3">
      <Stat
        label="CPU"
        metric="cpu"
        value={formatCPU(cpu.latest)}
        detail={shared > 0 ? "own units; shared instances not included" : "own units"}
        chart={<Sparkline values={cpu.values} floor={chartTop(cpu)} width={110} height={32} />}
      />
      <Stat
        label="Memory"
        metric="memory"
        value={formatBytes(memory.latest)}
        detail={
          usage.latest
            ? `machine ${formatBytes(usage.latest.host.memory)} of ${formatBytes(usage.latest.host.memoryTotal)}`
            : "measuring"
        }
        chart={<Sparkline values={memory.values} floor={chartTop(memory)} width={110} height={32} />}
      />
      <Stat
        label="Running"
        metric="running"
        value={running}
        valueClass={valueClass}
        detail={`of ${String(own.length)} services and resources${shared > 0 ? ` · ${String(shared)} shared` : ""}`}
      />
    </div>
  )
}
