import { PlayIcon, RotateCwIcon, ScrollTextIcon, SquareIcon } from "lucide-react"

import { useOwnerId } from "@/api/workspaces"
import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { RowAction, tone } from "@/components/row-action"
import { ExternalCell, NoUsageCells, RemoteLink } from "@/components/remote"
import { HealthBadge } from "@/components/health-badge"
import { StatusBadge } from "@/components/status-badge"
import { BusyIcon } from "@/components/ui/spinner"
import { TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { EnvDialog } from "@/features/workspaces/components/env-dialog"
import { OpenIn } from "@/features/workspaces/components/open-in"
import { PublicURL } from "@/features/workspaces/components/public-url"
import { RestartMark } from "@/features/workspaces/components/restart-mark"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { useServiceActions } from "@/features/workspaces/api/services"
import { useOpenUnit } from "@/features/workspaces/hooks/use-open-unit"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"
import { moving } from "@/utils/status"

interface ServiceRow {
  usage: UsageRow
  name: string
  status: string
  /** service is the workspace's service; a remote of the template with no local counterpart has none. */
  service?: c.ServiceState
  /** remote is where the row runs when it runs elsewhere: a service's remote, or an external remote. */
  remote?: c.RemoteUnit
}

const columns: ColumnSpec<ServiceRow>[] = [
  { id: "name", header: "Service", sort: { by: "name", value: (r) => r.name } },
  { id: "status", header: "Status", sort: { by: "status", value: (r) => r.status } },
  ...usageColumns<ServiceRow>((r) => r.usage),
  { id: "url", header: "URL" },
]

const facets: FacetSpec<ServiceRow>[] = [
  { id: "status", label: "Status", all: "All statuses", value: (r) => r.status, status: true },
]

const search = { placeholder: "Search services", text: (r: ServiceRow) => r.name }

/**
 * ServicesTab is a workspace's services: how each runs, where its code comes from, status, usage and actions. A
 * service that runs elsewhere, and a remote that has no service here, show where they answer and run nothing here.
 */
export function ServicesTab({ workspace }: { workspace: c.Workspace }) {
  const name = workspace.name
  const usage = useUsage()
  // A shared service's usage is its shared instance's, which the instance list names.
  const ownerOf = useOwnerId(workspace.id)
  const open = useOpenUnit(name)

  return (
    <DataTable
      data={[
        ...workspace.services.map((service): ServiceRow => ({
          service,
          name: service.name,
          status: service.status,
          remote: service.remote,
          usage: usageOf((metric) => usage.unit(ownerOf(service.shared), service.name, metric)),
        })),
        ...(workspace.external ?? []).map((remote): ServiceRow => ({
          name: remote.name ?? remote.url,
          status: remote.status,
          remote,
          usage: usageOf((metric) => usage.unit(workspace.id, remote.name ?? remote.url, metric)),
        })),
      ]}
      columns={columns}
      search={search}
      facets={facets}
      rowId={(r) => r.name}
      defaultSort={{ id: "name", desc: false }}
      noun="services"
      actions
      renderRow={(r) => {
        const s = r.service

        return (
          <TableRow
            className="cursor-pointer"
            onClick={() => {
              open(r.name)
            }}
          >
            <TableCell>
              {s && !r.remote ? (
                <ServiceName service={s} />
              ) : (
                <UnitCell framework="remote" remote={r.remote} name={r.name} />
              )}
            </TableCell>
            <TableCell>
              <div className="flex flex-col items-start gap-1">
                <StatusBadge status={r.status} />
                {s && !r.remote && <HealthBadge health={s.health} reason={s.healthReason} restarts={s.restarts} />}
                {s && !r.remote && <RestartMark workspace={name} service={s} />}
              </div>
            </TableCell>
            {r.remote ? <NoUsageCells /> : <UsageCells row={r.usage} memoryLimit={s?.limits?.memory} />}
            <TableCell onClick={stopRowClick}>
              {r.remote && (s ? <RemoteLink remote={r.remote} /> : <ExternalCell remote={r.remote} />)}
              {s?.publicUrl && !r.remote && <PublicURL url={s.publicUrl} next={s.nextUrl} className="max-w-72" />}
              {s?.aliases?.map((alias) => (
                <span
                  key={alias}
                  className="block max-w-72 truncate font-mono text-xs text-muted-foreground"
                  title={`${alias} reaches this service through lo checkout`}
                >
                  also {alias}
                </span>
              ))}
            </TableCell>
            <TableCell onClick={stopRowClick}>
              {s && !r.remote && (
                <ServiceActions
                  workspace={name}
                  service={s}
                  onLogs={() => {
                    open(s.name, "logs")
                  }}
                />
              )}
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
