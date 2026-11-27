import { ActivityIcon, ContainerIcon, CpuIcon, MemoryStickIcon, type LucideIcon } from "lucide-react"

export type Metric = "cpu" | "memory" | "vm" | "running"

/** metrics give each measure its icon and color, the same on every card, chart, cell and bar. */
export const metrics: Record<Metric, { icon: LucideIcon; text: string; chip: string; bar: string }> = {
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
