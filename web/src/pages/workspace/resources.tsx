import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { HistoryIcon, RotateCcwIcon, ScrollTextIcon } from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { useUsage } from "@/api/usage"
import { Confirm } from "@/components/confirm"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { RowAction, tone } from "@/components/row-action"
import { StatusBadge } from "@/components/status-badge"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { CPUCell, MemoryCell } from "@/components/usage-cards"
import { stopRowClick } from "@/lib/rows"

/** isolationLabel says where a resource's data lives. */
function isolationLabel(r: c.ResourceState) {
  if (r.shared) {
    return `shared ${r.shared}`
  }

  return r.isolation === "database"
    ? "database on a shared server"
    : "own container"
}

export function ResourcesTab({ workspace }: { workspace: c.Workspace }) {
  const usage = useUsage()
  const navigate = useNavigate()
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const [resetting, setResetting] = useState<string | null>(null)

  const ownerOf = (r: c.ResourceState) =>
    r.shared
      ? (shared.data?.find((i) => `${i.service}@${i.ref}` === r.shared)?.id ??
        "")
      : workspace.id
  const hostMemory = usage.latest?.host.memoryTotal ?? 0
  const open = (unit: string, tab?: string) => {
    void navigate({
      to: "/workspaces/$name/units/$unit",
      params: { name: workspace.name, unit },
      search: { tab },
    })
  }

  return (
    <>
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
          {workspace.resources.map((r) => {
            // Only a resource with its own container has logs of its own; a database on a shared server has none.
            const ownUnit = !r.shared && r.isolation === "instance"

            return (
              <TableRow
                key={r.name}
                className="cursor-pointer"
                onClick={() => {
                  open(r.name)
                }}
              >
                <TableCell>
                  <div className="flex items-center gap-2.5">
                    <FrameworkLogo framework={r.kind} />
                    <div className="min-w-0">
                      <div className="font-medium">{r.name}</div>
                      <div className="text-xs text-muted-foreground">
                        {frameworkLabel(r.kind)}
                        {r.hostPort ? ` · :${String(r.hostPort)}` : ""}
                      </div>
                    </div>
                  </div>
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {isolationLabel(r)}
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
                  <div className="flex justify-end gap-1">
                    <RowAction
                      label={`Reset ${r.name} from its seed`}
                      tone={tone.reset}
                      disabled={Boolean(r.shared)}
                      onClick={() => {
                        setResetting(r.name)
                      }}
                    >
                      <RotateCcwIcon />
                    </RowAction>
                    {ownUnit && (
                      <>
                        <RowAction
                          label={`Logs of ${r.name}`}
                          tone={tone.logs}
                          onClick={() => {
                            open(r.name, "logs")
                          }}
                        >
                          <ScrollTextIcon />
                        </RowAction>
                        <RowAction
                          label={`Earlier runs of ${r.name}`}
                          tone={tone.history}
                          onClick={() => {
                            open(r.name, "history")
                          }}
                        >
                          <HistoryIcon />
                        </RowAction>
                      </>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <Confirm
        open={resetting !== null}
        onOpenChange={(o) => {
          if (!o) {
            setResetting(null)
          }
        }}
        title={`Reset ${resetting ?? ""}?`}
        description="It re-creates the resource from its seed; everything written to it is lost."
        action="Reset"
        run={async () => {
          const name = resetting ?? ""
          await api.reset(workspace.name, name)

          return `${name} reset from its seed`
        }}
      />
    </>
  )
}
