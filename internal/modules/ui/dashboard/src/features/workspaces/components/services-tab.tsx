import { PlayIcon, RotateCwIcon, ScrollTextIcon, SquareIcon } from "lucide-react"

import { useOwnerId } from "@/api/workspaces"
import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { RowAction, tone } from "@/components/row-action"
import { StatusBadge } from "@/components/status-badge"
import { BusyIcon } from "@/components/ui/spinner"
import { TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { EnvDialog } from "@/features/workspaces/components/env-dialog"
import { OpenIn } from "@/features/workspaces/components/open-in"
import { PublicURL } from "@/features/workspaces/components/public-url"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { useServiceActions } from "@/features/workspaces/api/services"
import { useOpenUnit } from "@/features/workspaces/hooks/use-open-unit"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"
import { moving } from "@/utils/status"

interface ServiceRow {
  usage: UsageRow
  service: c.ServiceState
}

const columns: ColumnSpec<ServiceRow>[] = [
  { id: "name", header: "Service", sort: { by: "name", value: (r) => r.service.name } },
  { id: "status", header: "Status", sort: { by: "status", value: (r) => r.service.status } },
  ...usageColumns<ServiceRow>((r) => r.usage),
  { id: "url", header: "URL" },
]

const facets: FacetSpec<ServiceRow>[] = [
  { id: "status", label: "Status", all: "All statuses", value: (r) => r.service.status, status: true },
]

const search = { placeholder: "Search services", text: (r: ServiceRow) => r.service.name }

/** ServicesTab is a workspace's services: how each runs, where its code comes from, status, usage and actions. */
export function ServicesTab({ workspace }: { workspace: c.Workspace }) {
  const name = workspace.name
  const usage = useUsage()
  // A shared service's usage is its shared instance's, which the instance list names.
  const ownerOf = useOwnerId(workspace.id)
  const open = useOpenUnit(name)

  return (
    <DataTable
      data={workspace.services.map((service) => ({
        service,
        usage: usageOf((metric) => usage.unit(ownerOf(service.shared), service.name, metric)),
      }))}
      columns={columns}
      search={search}
      facets={facets}
      rowId={(r) => r.service.name}
      defaultSort={{ id: "name", desc: false }}
      noun="services"
      actions
      renderRow={(r) => {
        const s = r.service

        return (
          <TableRow
            className="cursor-pointer"
            onClick={() => {
              open(s.name)
            }}
          >
            <TableCell>
              <ServiceName service={s} />
            </TableCell>
            <TableCell>
              <StatusBadge status={s.status} />
            </TableCell>
            <UsageCells row={r.usage} />
            <TableCell onClick={stopRowClick}>
              {s.publicUrl && <PublicURL url={s.publicUrl} next={s.nextUrl} className="max-w-72" />}
            </TableCell>
            <TableCell onClick={stopRowClick}>
              <ServiceActions
                workspace={name}
                service={s}
                onLogs={() => {
                  open(s.name, "logs")
                }}
              />
            </TableCell>
          </TableRow>
        )
      }}
    />
  )
}

function ServiceName({ service: s }: { service: c.ServiceState }) {
  return (
    <UnitCell
      framework={s.framework}
      run={s.run}
      name={s.name}
      details={[
        s.hostPort === undefined ? undefined : `:${String(s.hostPort)}`,
        s.command && s.run === "process" ? s.command : undefined,
        s.shared ? `shared ${s.shared}` : undefined,
      ]}
      title={s.command}
      truncate
      detailClassName="max-w-56"
    />
  )
}

interface ServiceActionsProps {
  workspace: string
  service: c.ServiceState
  onLogs: () => void
}

/** ServiceActions are a row's icon actions: Restart and Stop while it runs, Start when it does not. */
function ServiceActions({ workspace, service: s, onLogs }: ServiceActionsProps) {
  const { up, down, restart } = useServiceActions(workspace, s.name)
  // A unit lo moves from anywhere, the CLI too, takes no action until it settles.
  const busy = up.isPending || down.isPending || restart.isPending || moving(s.status)
  const running = s.status === "running"

  return (
    <div className="flex justify-end gap-1">
      {running && (
        <RowAction
          label={`Restart ${s.name}`}
          tone={tone.restart}
          disabled={busy || Boolean(s.shared)}
          onClick={() => {
            restart.mutate()
          }}
        >
          <BusyIcon busy={restart.isPending}>
            <RotateCwIcon />
          </BusyIcon>
        </RowAction>
      )}
      {/* One button starts and stops, so it stays mounted while the service changes and plays its beat when done. */}
      <RowAction
        label={`${running ? "Stop" : "Start"} ${s.name}`}
        tone={running ? tone.stop : tone.start}
        disabled={busy}
        onClick={() => {
          if (running) {
            down.mutate()
          } else {
            up.mutate()
          }
        }}
      >
        <BusyIcon busy={up.isPending || down.isPending}>{running ? <SquareIcon /> : <PlayIcon />}</BusyIcon>
      </RowAction>
      <RowAction label={`Logs of ${s.name}`} tone={tone.logs} onClick={onLogs}>
        <ScrollTextIcon />
      </RowAction>
      <EnvDialog workspace={workspace} service={s.name} />
      {!s.shared && <OpenIn workspace={workspace} service={s.name} />}
    </div>
  )
}
