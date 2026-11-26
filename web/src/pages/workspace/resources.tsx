import { RotateCcwIcon } from "lucide-react"

import { api } from "@/api/client"
import type * as c from "@/api/contract"
import { Confirm } from "@/components/confirm"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"

export function ResourcesTab({ workspace }: { workspace: c.Workspace }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Kind</TableHead>
          <TableHead>Isolation</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>Port</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspace.resources.map((r) => (
          <TableRow key={r.name}>
            <TableCell className="font-medium">
              {r.name}
              {r.shared && (
                <span className="ml-2 text-xs text-muted-foreground">
                  shared {r.shared}
                </span>
              )}
            </TableCell>
            <TableCell>{r.kind}</TableCell>
            <TableCell className="text-muted-foreground">
              {r.isolation}
            </TableCell>
            <TableCell>
              <StatusBadge status={r.status} />
            </TableCell>
            <TableCell className="tabular-nums">{r.hostPort ?? ""}</TableCell>
            <TableCell>
              <Confirm
                title={`Reset ${r.name}?`}
                description="It re-creates the resource from its seed; everything written to it is lost."
                action="Reset"
                run={async () => {
                  await api.reset(workspace.name, r.name)

                  return `${r.name} reset from its seed`
                }}
                trigger={
                  <Button variant="ghost" size="sm">
                    <RotateCcwIcon data-icon="inline-start" />
                    Reset
                  </Button>
                }
              />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
