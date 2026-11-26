import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { stopRowClick } from "@/lib/rows"
import { RotateCcwIcon } from "lucide-react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { useUsage } from "@/api/usage"
import { Confirm } from "@/components/confirm"
import { FrameworkLogo } from "@/components/framework-logo"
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
import { CPUCell, MemoryCell } from "@/components/usage-cards"

export function ResourcesTab({ workspace }: { workspace: c.Workspace }) {
  const usage = useUsage()
  const navigate = useNavigate()
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const ownerOf = (r: c.ResourceState) =>
    r.shared
      ? (shared.data?.find((i) => `${i.service}@${i.ref}` === r.shared)?.id ??
        "")
      : workspace.id
  const hostMemory = usage.latest?.host.memoryTotal ?? 0

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Isolation</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>CPU</TableHead>
          <TableHead>Memory</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspace.resources.map((r) => (
          <TableRow
            key={r.name}
            className="cursor-pointer"
            onClick={() => {
              void navigate({
                to: "/workspaces/$name/units/$unit",
                params: { name: workspace.name, unit: r.name },
              })
            }}
          >
            <TableCell>
              <div className="flex items-center gap-2.5">
                <FrameworkLogo framework={r.kind} />
                <div>
                  <div className="font-medium">{r.name}</div>
                  <div className="text-xs text-muted-foreground">
                    {r.kind}
                    {r.shared ? ` · shared ${r.shared}` : ""}
                  </div>
                </div>
              </div>
            </TableCell>
            <TableCell className="text-muted-foreground">
              {r.isolation}
              {r.hostPort ? ` · :${String(r.hostPort)}` : ""}
            </TableCell>
            <TableCell>
              <StatusBadge status={r.status} />
            </TableCell>
            <TableCell>
              <CPUCell series={usage.unit(ownerOf(r), r.name, "cpu")} />
            </TableCell>
            <TableCell>
              <MemoryCell
                series={usage.unit(ownerOf(r), r.name, "memory")}
                max={usage.limit(ownerOf(r), r.name) ?? hostMemory}
              />
            </TableCell>
            <TableCell onClick={stopRowClick}>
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
