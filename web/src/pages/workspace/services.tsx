import { useQuery } from "@tanstack/react-query"
import {
  EyeIcon,
  EyeOffIcon,
  PlayIcon,
  ScrollTextIcon,
  SquareIcon,
  VariableIcon,
} from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { useAct } from "@/lib/act"
import { useUsage } from "@/api/usage"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { CPUCell, MemoryCell } from "@/components/usage-cards"

export function ServicesTab({
  workspace,
  onLogs,
}: {
  workspace: c.Workspace
  onLogs: (unit: string) => void
}) {
  const name = workspace.name
  const usage = useUsage()
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const up = useAct(
    (svc: string) => api.up(name, [svc]),
    (r, svc) => (r.failed.includes(svc) ? `${svc} failed` : `${svc} is running`)
  )
  const down = useAct(
    (svc: string) => api.down(name, [svc]),
    (_, svc) => `${svc} stopped`
  )

  // A shared service's usage is its shared instance's, which the instance list names.
  const ownerOf = (s: c.ServiceState) =>
    s.shared
      ? (shared.data?.find((i) => `${i.service}@${i.ref}` === s.shared)?.id ??
        "")
      : workspace.id
  const hostMemory = usage.latest?.host.memoryTotal ?? 0

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Service</TableHead>
          <TableHead>Runs as</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>CPU</TableHead>
          <TableHead>Memory</TableHead>
          <TableHead>URL</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspace.services.map((s) => (
          <TableRow key={s.name}>
            <TableCell>
              <div className="flex items-center gap-2.5">
                <FrameworkLogo framework={s.framework} run={s.run} />
                <div className="min-w-0">
                  <div className="font-medium">{s.name}</div>
                  <div
                    className="max-w-56 truncate text-xs text-muted-foreground"
                    title={s.command}
                  >
                    {frameworkLabel(s.framework, s.run)}
                    {s.shared ? ` · shared ${s.shared}` : ""}
                    {s.command && s.run === "process" ? ` · ${s.command}` : ""}
                  </div>
                </div>
              </div>
            </TableCell>
            <TableCell className="text-muted-foreground">
              {s.run}
              {s.hostPort ? ` · :${String(s.hostPort)}` : ""}
            </TableCell>
            <TableCell>
              <StatusBadge status={s.status} />
            </TableCell>
            <TableCell>
              <CPUCell series={usage.unit(ownerOf(s), s.name, "cpu")} />
            </TableCell>
            <TableCell>
              <MemoryCell
                series={usage.unit(ownerOf(s), s.name, "memory")}
                max={usage.limit(ownerOf(s), s.name) ?? hostMemory}
              />
            </TableCell>
            <TableCell>
              {s.publicUrl && (
                <a
                  href={s.publicUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="hover:underline"
                >
                  {s.publicUrl}
                </a>
              )}
            </TableCell>
            <TableCell>
              <div className="flex justify-end gap-1">
                <Action
                  label={`Start ${s.name}`}
                  disabled={up.isPending}
                  onClick={() => {
                    up.mutate(s.name)
                  }}
                >
                  <PlayIcon />
                </Action>
                <Action
                  label={`Stop ${s.name}`}
                  disabled={down.isPending}
                  onClick={() => {
                    down.mutate(s.name)
                  }}
                >
                  <SquareIcon />
                </Action>
                <Action
                  label={`Logs of ${s.name}`}
                  onClick={() => {
                    onLogs(s.name)
                  }}
                >
                  <ScrollTextIcon />
                </Action>
                <EnvDialog workspace={name} service={s.name} />
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function Action(props: {
  label: string
  disabled?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={props.label}
          disabled={props.disabled}
          onClick={props.onClick}
        >
          {props.children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{props.label}</TooltipContent>
    </Tooltip>
  )
}

/** EnvDialog shows a service's resolved env, as `lo env`; secrets stay masked until revealed. */
function EnvDialog({
  workspace,
  service,
}: {
  workspace: string
  service: string
}) {
  const [open, setOpen] = useState(false)
  const [reveal, setReveal] = useState(false)
  const env = useQuery({
    queryKey: keys.env(workspace, service, reveal),
    queryFn: () => api.env(workspace, service, reveal),
    enabled: open,
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        setReveal(false)
      }}
    >
      <Tooltip>
        <TooltipTrigger asChild>
          <DialogTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`Env of ${service}`}
            >
              <VariableIcon />
            </Button>
          </DialogTrigger>
        </TooltipTrigger>
        <TooltipContent>Env of {service}</TooltipContent>
      </Tooltip>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Env of {service}</DialogTitle>
          <DialogDescription>
            What {service} starts with, references resolved.
          </DialogDescription>
        </DialogHeader>
        <Button
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => {
            setReveal(!reveal)
          }}
        >
          {reveal ? (
            <EyeOffIcon data-icon="inline-start" />
          ) : (
            <EyeIcon data-icon="inline-start" />
          )}
          {reveal ? "Mask secrets" : "Reveal secrets"}
        </Button>
        {env.data === undefined ? (
          <Skeleton className="h-40" />
        ) : (
          <ScrollArea className="max-h-96">
            <Table>
              <TableBody>
                {env.data.map((v) => (
                  <TableRow key={v.name}>
                    <TableCell className="font-mono text-xs">
                      {v.name}
                    </TableCell>
                    <TableCell className="font-mono text-xs break-all whitespace-normal">
                      {v.value}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </ScrollArea>
        )}
      </DialogContent>
    </Dialog>
  )
}
