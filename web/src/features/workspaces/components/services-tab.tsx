import { useNavigate } from "@tanstack/react-router"
import { PlayIcon, RotateCwIcon, ScrollTextIcon, SquareIcon } from "lucide-react"

import { useSharedInstances } from "@/api/workspaces"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RowAction, tone } from "@/components/row-action"
import { StatusBadge } from "@/components/status-badge"
import { BusyIcon } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { EnvDialog } from "@/features/workspaces/components/env-dialog"
import { OpenIn } from "@/features/workspaces/components/open-in"
import { PublicURL } from "@/features/workspaces/components/public-url"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { useServiceActions } from "@/features/workspaces/api/services"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"
import { moving } from "@/utils/status"

/** ServicesTab is a workspace's services: how each runs, where its code comes from, status, usage and actions. */
export function ServicesTab({ workspace }: { workspace: c.Workspace }) {
  const name = workspace.name
  const navigate = useNavigate()
  const usage = useUsage()
  const shared = useSharedInstances()

  // A shared service's usage is its shared instance's, which the instance list names.
  const ownerOf = (s: c.ServiceState) =>
    s.shared ? (shared.data?.find((i) => `${i.service}@${i.ref}` === s.shared)?.id ?? "") : workspace.id
  const open = (svc: string, tab?: string) => {
    void navigate({
      to: "/workspaces/$name/units/$unit",
      params: { name, unit: svc },
      search: { tab },
    })
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Service</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>CPU</TableHead>
          <TableHead>Memory</TableHead>
          <TableHead>URL</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspace.services.map((s) => (
          <TableRow
            key={s.name}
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
            <TableCell>
              <UsageCell series={usage.unit(ownerOf(s), s.name, "cpu")} />
            </TableCell>
            <TableCell>
              <UsageCell series={usage.unit(ownerOf(s), s.name, "memory")} />
            </TableCell>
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
        ))}
      </TableBody>
    </Table>
  )
}

function ServiceName({ service: s }: { service: c.ServiceState }) {
  return (
    <div className="flex items-center gap-2.5">
      <ServiceLogo framework={s.framework} run={s.run} />
      <div className="min-w-0">
        <div className="font-medium">{s.name}</div>
        <div className="max-w-56 truncate text-xs text-muted-foreground" title={s.command}>
          {frameworkLabel(s.framework, s.run)}
          {s.hostPort === undefined ? "" : ` · :${String(s.hostPort)}`}
          {s.command && s.run === "process" ? ` · ${s.command}` : ""}
          {s.shared ? ` · shared ${s.shared}` : ""}
        </div>
      </div>
    </div>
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
