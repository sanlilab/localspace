import { createContext, use, useEffect, useState, type ReactNode } from "react"

import type * as c from "./contract"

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
    const source = new EventSource("/api/usage")
    source.onmessage = (message: MessageEvent<string>) => {
      const sample = JSON.parse(message.data) as c.Usage
      setSamples((s) => [...s.slice(1 - kept), sample])
    }

    return () => {
      source.close()
    }
  }, [])

  return <UsageContext value={samples}>{children}</UsageContext>
}

/** Series is one value over the kept samples, oldest first, and its latest value. */
export interface Series {
  values: number[]
  latest: number
}

function series(values: number[]): Series {
  return { values, latest: values.at(-1) ?? 0 }
}

/** useUsage gives the samples and helpers that sum units over them. */
export function useUsage() {
  const samples = use(UsageContext)
  const latest = samples.at(-1)

  const sum = (
    pick: (u: c.UnitUsage) => boolean,
    of: "cpu" | "memory"
  ): Series =>
    series(
      samples.map((s) =>
        s.units.filter(pick).reduce((total, u) => total + u[of], 0)
      )
    )

  return {
    latest,
    /** owners sums every unit of the given owners: workspaces or shared instances. */
    owners: (ids: string[], of: "cpu" | "memory") =>
      sum((u) => ids.includes(u.owner), of),
    /** unit is one unit of one owner. */
    unit: (owner: string, name: string, of: "cpu" | "memory") =>
      sum((u) => u.owner === owner && u.unit === name, of),
    /** limit is the most one unit may use, as its engine reports it. */
    limit: (owner: string, name: string) =>
      latest?.units.find((u) => u.owner === owner && u.unit === name)
        ?.memoryLimit,
  }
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
