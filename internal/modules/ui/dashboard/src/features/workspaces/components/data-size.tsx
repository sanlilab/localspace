import type * as c from "@/types/api"
import { formatBytes } from "@/lib/usage"

interface DataSizeProps {
  resource: c.ResourceState
  sizes: c.DataSize[] | undefined
  loading: boolean
}

/**
 * DataSize is how much data a resource holds in its volumes, as Docker measures it; a placeholder while it is
 * measured. A database on a shared server or a shared instance's resource is not measured here, and says where its
 * data lives instead.
 */
export function DataSize({ resource: r, sizes, loading }: DataSizeProps) {
  const size = sizes?.find((s) => s.resource === r.name)

  if (size !== undefined) {
    return <span className="font-medium tabular-nums">{formatBytes(size.bytes)}</span>
  }

  if (r.shared || r.isolation === "database") {
    return <span className="text-xs text-muted-foreground">{r.shared ? "the shared instance's" : "on the server"}</span>
  }

  return loading ? (
    <span className="my-0.5 block h-4 w-16 animate-pulse rounded bg-muted" aria-label="Measuring" />
  ) : null
}
