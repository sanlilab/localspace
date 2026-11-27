import { RotateCcwIcon } from "lucide-react"

import type * as c from "@/types/api"
import { RowAction, tone } from "@/components/row-action"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useDataSizes } from "@/features/workspaces/api/workspaces"
import { ResourceName } from "@/features/workspaces/components/resource-actions"
import { formatBytes } from "@/lib/usage"

interface VolumesTableProps {
  workspace: string
  volumes: c.ResourceState[]
  onReset: (name: string) => void
}

/** VolumesTable lists volumes as storage: where they are mounted, how much they hold and how long their data lasts. */
export function VolumesTable({ workspace, volumes, onReset }: VolumesTableProps) {
  const sizes = useDataSizes(workspace)

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Volume</TableHead>
          <TableHead>Mounted in</TableHead>
          <TableHead>Data</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {volumes.map((v) => (
          <TableRow key={v.name}>
            <TableCell>
              <ResourceName resource={v} />
            </TableCell>
            <TableCell>
              {v.mountedBy?.map((m) => (
                <div key={m.service} className="flex items-baseline gap-2">
                  <span className="font-medium">{m.service}</span>
                  <span className="font-mono text-xs text-muted-foreground">{m.path}</span>
                </div>
              )) ?? <span className="text-muted-foreground">no service</span>}
            </TableCell>
            <TableCell>
              <DataCell volume={v} sizes={sizes.data} loading={sizes.isPending} />
            </TableCell>
            <TableCell>
              <div className="flex justify-end">
                <RowAction
                  label={`Reset ${v.name}`}
                  tone={tone.reset}
                  disabled={Boolean(v.shared)}
                  onClick={() => {
                    onReset(v.name)
                  }}
                >
                  <RotateCcwIcon />
                </RowAction>
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/**
 * DataCell is how much a volume holds, measured by Docker, over how long its data lasts. A shared volume is its
 * shared instance's, which this workspace does not measure.
 */
function DataCell({ volume: v, sizes, loading }: { volume: c.ResourceState; sizes?: c.DataSize[]; loading: boolean }) {
  const size = sizes?.find((s) => s.resource === v.name)

  return (
    <div className="flex flex-col">
      {size !== undefined && <span className="font-medium tabular-nums">{formatBytes(size.bytes)}</span>}
      {size === undefined && loading && !v.shared && (
        <span className="my-0.5 h-4 w-16 animate-pulse rounded bg-muted" aria-label="Measuring" />
      )}
      <span className="text-xs text-muted-foreground">
        {v.shared ? `shared with ${v.shared}` : "kept across down, removed with the workspace"}
      </span>
    </div>
  )
}
