import { ActivityIcon, ContainerIcon, CpuIcon, MemoryStickIcon, type LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { Skeleton } from "skullet/react"

import type * as c from "@/api/contract"
import { sampleHost } from "@/api/samples"
import { formatBytes, formatCPU, useUsage, type Series } from "@/api/usage"
import { Sparkline, UsageBar } from "@/components/sparkline"
import { Card, CardContent } from "@/components/ui/card"
import { cn } from "@/lib/utils"

/** Metrics give each measure its icon and color, the same on every card, chart and bar. */
const metrics: Record<Metric, { icon: LucideIcon; text: string; chip: string; bar: string }> = {
  cpu: {
    icon: CpuIcon,
    text: "text-sky-500",
    chip: "bg-sky-500/10 text-sky-600 dark:text-sky-400",
    bar: "bg-sky-500",
  },
  memory: {
    icon: MemoryStickIcon,
    text: "text-violet-500",
    chip: "bg-violet-500/10 text-violet-600 dark:text-violet-400",
    bar: "bg-violet-500",
  },
  vm: {
    icon: ContainerIcon,
    text: "text-blue-500",
    chip: "bg-blue-500/10 text-blue-600 dark:text-blue-400",
    bar: "bg-blue-500",
  },
  running: {
    icon: ActivityIcon,
    text: "text-emerald-500",
    chip: "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400",
    bar: "bg-emerald-500",
  },
}

export type Metric = "cpu" | "memory" | "vm" | "running"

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
            <span className={cn("text-2xl font-semibold tabular-nums", valueClass)}>{value}</span>
            <span className="truncate text-xs text-muted-foreground">{detail}</span>
          </div>
          <div className={m.text}>{chart}</div>
        </div>
      </CardContent>
    </Card>
  )
}

/** CPUCell and MemoryCell are the usage columns of a table row, in the metrics' colors. */
export function CPUCell({ series }: { series: Series }) {
  return (
    <div className="flex items-center gap-2">
      <Sparkline values={series.values} floor={cpuFloor} className={metrics.cpu.text} />
      <span className="w-12 text-xs text-muted-foreground tabular-nums">{formatCPU(series.latest)}</span>
    </div>
  )
}

/** CPU charts top out at no less than 1% of a core, so an idle service draws a flat line, not its noise. */
const cpuFloor = 1

/**
 * MemoryCell charts memory over the last samples like CPU, its top a quarter above the peak so a steady service draws
 * a level line below the top; the share of the host's memory is in the tooltip.
 */
export function MemoryCell({ series, max }: { series: Series; max: number }) {
  const share = max > 0 ? `${((series.latest / max) * 100).toFixed(1)}% of ${formatBytes(max)}` : undefined

  return (
    <div className="flex items-center gap-2" title={share}>
      <Sparkline values={series.values} floor={Math.max(...series.values, 1) * 1.25} className={metrics.memory.text} />
      <span className="w-14 text-xs text-muted-foreground tabular-nums">{formatBytes(series.latest)}</span>
    </div>
  )
}

/** runningClass colors a count of running units: green when all run, amber when some do not, red on a failure. */
function runningClass(running: number, total: number, failed: number) {
  if (failed > 0) {
    return "text-red-600 dark:text-red-400"
  }

  return running === total ? "text-emerald-600 dark:text-emerald-400" : "text-amber-600 dark:text-amber-400"
}

const live = (s: string) => s === "running" || s === "ready"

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
    ...workspaces.flatMap((w) => [...w.services.filter((s) => !s.shared), ...w.resources]),
    ...shared.map((s) => ({
      status: s.status === "up" ? "running" : s.status,
    })),
  ]
  const failed = units.filter((u) => u.status === "failed").length
  const running = units.filter((u) => live(u.status)).length

  return (
    <Skeleton loading={loading} label="Measuring usage">
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat
          label="CPU, every workspace"
          metric="cpu"
          value={formatCPU(cpu.latest)}
          detail={`of ${String(host.cpus)} cores · machine ${formatCPU(host.cpu)}`}
          chart={<Sparkline values={cpu.values} floor={cpuFloor} width={90} height={32} />}
        />
        <Stat
          label="Memory, every workspace"
          metric="memory"
          value={formatBytes(memory.latest)}
          detail={`machine ${formatBytes(host.memory)} of ${formatBytes(host.memoryTotal)}`}
          chart={<Sparkline values={memory.values} width={90} height={32} />}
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
          valueClass={runningClass(running, units.length, failed)}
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
  const own = [...w.services.filter((s) => !s.shared), ...w.resources]
  const shared = w.services.filter((s) => s.shared).length
  const running = own.filter((u) => live(u.status)).length
  const failed = own.filter((u) => u.status === "failed").length

  return (
    <div className="grid grid-cols-3 gap-4">
      <Stat
        label="CPU"
        metric="cpu"
        value={formatCPU(cpu.latest)}
        detail={shared > 0 ? "own units; shared instances not included" : "own units"}
        chart={<Sparkline values={cpu.values} floor={cpuFloor} width={110} height={32} />}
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
        chart={<Sparkline values={memory.values} width={110} height={32} />}
      />
      <Stat
        label="Running"
        metric="running"
        value={running}
        valueClass={runningClass(running, own.length, failed)}
        detail={`of ${String(own.length)} services and resources${shared > 0 ? ` · ${String(shared)} shared` : ""}`}
      />
    </div>
  )
}
