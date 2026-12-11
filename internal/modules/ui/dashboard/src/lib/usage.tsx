import { createContext, use, useEffect, useState, type ReactNode } from "react"

import type * as c from "@/types/api"
import { decode } from "@/lib/decode"
import { openStream } from "@/lib/stream.client"

/** How many samples the page keeps: two minutes at the server's 2 s period. */
const kept = 60

const UsageContext = createContext<c.Usage[]>([])

/**
 * UsageStream follows /api/usage while the page is open. The server measures only while someone follows, and sends
 * the samples it kept first, so charts start with the recent past.
 */
export function UsageStream({ children }: { children: ReactNode }) {
  const [samples, setSamples] = useState<c.Usage[]>([])

  useEffect(() => {
    const source = openStream("/api/usage")
    // Each connection, the first and every reconnect, starts with the samples the server kept, so the page drops what
    // it had rather than drawing those minutes twice.
    source.addEventListener("open", () => {
      setSamples([])
    })
    source.addEventListener("message", (message: MessageEvent<string>) => {
      const sample = decode<c.Usage>(message.data)
      setSamples((s) => [...s.slice(1 - kept), sample])
    })

    return () => {
      source.close()
    }
  }, [])

  return <UsageContext value={samples}>{children}</UsageContext>
}

/** UsageMetric is what a series measures: CPU in percent of one core, or memory in bytes. */
export type UsageMetric = "cpu" | "memory"

/** Series is one metric of some units over the kept samples, oldest first, its latest value, and its total. */
export interface Series {
  metric: UsageMetric
  values: number[]
  latest: number
  /** sampled says whether the latest sample has any of the units: a stopped unit has none, and reads 0 only for want of one. */
  sampled: boolean
  /** total is the most the units may use: every core of the host, or their memory limit, else the host's memory. */
  total: number
}

/** useUsage gives the samples and helpers that sum units over them. */
export function useUsage() {
  const samples = use(UsageContext)
  const latest = samples.at(-1)
  const hostTotal = (metric: UsageMetric) =>
    metric === "cpu" ? (latest?.host.cpus ?? 0) * 100 : (latest?.host.memoryTotal ?? 0)

  const sum = (pick: (u: c.UnitUsage) => boolean, metric: UsageMetric, total: number): Series => {
    const values = samples.map((s) => s.units.filter(pick).reduce((acc, u) => acc + u[metric], 0))

    return { metric, values, latest: values.at(-1) ?? 0, sampled: latest?.units.some(pick) ?? false, total }
  }
  const limit = (owner: string, name: string) =>
    latest?.units.find((u) => u.owner === owner && u.unit === name)?.memoryLimit

  return {
    latest,
    /** owners sums every unit of the given owners: workspaces or shared instances. */
    owners: (ids: string[], metric: UsageMetric) => sum((u) => ids.includes(u.owner), metric, hostTotal(metric)),
    /** unit is one unit of one owner. */
    unit: (owner: string, name: string, metric: UsageMetric) =>
      sum(
        (u) => u.owner === owner && u.unit === name,
        metric,
        (metric === "memory" ? limit(owner, name) : undefined) ?? hostTotal(metric)
      ),
    /** limit is the most one unit may use, as its engine reports it. */
    limit,
  }
}

/** reading is what a series measured last, or nothing for units the latest sample does not have. */
export function reading(s: Series) {
  return s.sampled ? s.latest : undefined
}

/** formatUsage writes a value of a metric: a CPU share or a size. */
export function formatUsage(metric: UsageMetric, value: number) {
  return metric === "cpu" ? formatCPU(value) : formatBytes(value)
}

/** formatBytes writes a size the way people read it: B, KB, MB, then GB. */
export function formatBytes(bytes: number) {
  const kb = bytes / 1024
  const mb = kb / 1024

  if (mb >= 1024) {
    return `${(mb / 1024).toFixed(1)} GB`
  }

  if (mb >= 1) {
    return `${mb.toFixed(0)} MB`
  }

  return kb >= 1 ? `${kb.toFixed(0)} KB` : `${String(bytes)} B`
}

/** formatCPU writes a CPU share as the server reports it: 100% is one core. */
export function formatCPU(percent: number) {
  return `${percent.toFixed(1)}%`
}

/** peak is the highest of a series' values; zero when it has none. */
export function peak(values: number[]) {
  return Math.max(0, ...values)
}
