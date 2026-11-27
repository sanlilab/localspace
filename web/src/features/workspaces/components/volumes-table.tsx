import { RotateCcwIcon } from "lucide-react"

import type * as c from "@/types/api"
import { RowAction, tone } from "@/components/row-action"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ResourceName } from "@/features/workspaces/components/resource-actions"

/** VolumesTable lists volumes as storage: where they are mounted and how long their data lasts. */
export function VolumesTable({ volumes, onReset }: { volumes: c.ResourceState[]; onReset: (name: string) => void }) {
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
            <TableCell className="text-muted-foreground">
              {v.shared ? `shared with ${v.shared}` : "kept across down, removed with the workspace"}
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
