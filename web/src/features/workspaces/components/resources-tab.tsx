import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { HistoryIcon, RotateCcwIcon, ScrollTextIcon } from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { useUsage } from "@/lib/usage"
import { Confirm } from "@/components/confirm-dialog"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { RowAction, tone } from "@/components/row-action"
import { StatusBadge } from "@/components/status-badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { stopRowClick } from "@/utils/rows"

/** isolationLabel says where a resource's data lives. */
function isolationLabel(r: c.ResourceState) {
  if (r.shared) {
    return `shared ${r.shared}`
  }

  return r.isolation === "database" ? "database on a shared server" : "own container"
}

export function ResourcesTab({ workspace }: { workspace: c.Workspace }) {
  const usage = useUsage()
  const navigate = useNavigate()
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const [resetting, setResetting] = useState<string | null>(null)

  const ownerOf = (r: c.ResourceState) =>
    r.shared ? (shared.data?.find((i) => `${i.service}@${i.ref}` === r.shared)?.id ?? "") : workspace.id
  const open = (unit: string, tab?: string) => {
    void navigate({
      to: "/workspaces/$name/units/$unit",
      params: { name: workspace.name, unit },
      search: { tab },
    })
  }

  // Volumes hold data and run nothing: no status, usage or logs, so they get a table of their own.
  const servers = workspace.resources.filter((r) => r.kind !== "volume")
  const volumes = workspace.resources.filter((r) => r.kind === "volume")
  const resettingVolume = volumes.some((v) => v.name === resetting)

  return (
    <>
      {(servers.length > 0 || volumes.length === 0) && (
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
            {servers.map((r) => (
              <TableRow
                key={r.name}
                className="cursor-pointer"
                onClick={() => {
                  open(r.name)
                }}
              >
                <TableCell>
                  <ResourceName resource={r} />
                </TableCell>
                <TableCell className="text-muted-foreground">{isolationLabel(r)}</TableCell>
                <TableCell>
                  <StatusBadge status={r.status} />
                </TableCell>
                <TableCell>
                  <UsageCell series={usage.unit(ownerOf(r), r.name, "cpu")} />
                </TableCell>
                <TableCell>
                  <UsageCell series={usage.unit(ownerOf(r), r.name, "memory")} />
                </TableCell>
                <TableCell onClick={stopRowClick}>
                  <ResourceActions
                    resource={r}
                    onReset={() => {
                      setResetting(r.name)
                    }}
                    onOpen={(tab) => {
                      open(r.name, tab)
                    }}
                  />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {volumes.length > 0 && <VolumesTable volumes={volumes} onReset={setResetting} />}
      <Confirm
        open={resetting !== null}
        onOpenChange={(o) => {
          if (!o) {
            setResetting(null)
          }
        }}
        title={`Reset ${resetting ?? ""}?`}
        description={
          resettingVolume
            ? "It empties the volume and unpacks its seed archive again, if it has one; everything written to it is lost."
            : "It re-creates the resource from its seed; everything written to it is lost."
        }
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

/** VolumesTable lists volumes as storage: where they are mounted and how long their data lasts. */
function VolumesTable({ volumes, onReset }: { volumes: c.ResourceState[]; onReset: (name: string) => void }) {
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

function ResourceName({ resource: r }: { resource: c.ResourceState }) {
  return (
    <div className="flex items-center gap-2.5">
      <FrameworkLogo framework={r.kind} />
      <div className="min-w-0">
        <div className="font-medium">{r.name}</div>
        <div className="text-xs text-muted-foreground">
          {frameworkLabel(r.kind)}
          {r.hostPort === undefined ? "" : ` · :${String(r.hostPort)}`}
        </div>
      </div>
    </div>
  )
}

interface ResourceActionsProps {
  resource: c.ResourceState
  onReset: () => void
  onOpen: (tab: "logs" | "history") => void
}

function ResourceActions({ resource: r, onReset, onOpen }: ResourceActionsProps) {
  // Only a resource with its own container has logs of its own; a database on a shared server has none.
  const ownUnit = !r.shared && r.isolation === "instance"

  return (
    <div className="flex justify-end gap-1">
      <RowAction
        label={`Reset ${r.name} from its seed`}
        tone={tone.reset}
        disabled={Boolean(r.shared)}
        onClick={onReset}
      >
        <RotateCcwIcon />
      </RowAction>
      {ownUnit && (
        <>
          <RowAction
            label={`Logs of ${r.name}`}
            tone={tone.logs}
            onClick={() => {
              onOpen("logs")
            }}
          >
            <ScrollTextIcon />
          </RowAction>
          <RowAction
            label={`Earlier runs of ${r.name}`}
            tone={tone.history}
            onClick={() => {
              onOpen("history")
            }}
          >
            <HistoryIcon />
          </RowAction>
        </>
      )}
    </div>
  )
}
