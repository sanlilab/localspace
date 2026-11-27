import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { EyeIcon, EyeOffIcon, PlayIcon, RotateCwIcon, ScrollTextIcon, SquareIcon, VariableIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/api/client"
import { sampleEnv } from "@/api/samples"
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useAct } from "@/lib/act"
import { stopRowClick } from "@/lib/rows"
import { cn } from "@/lib/utils"
import { useUsage } from "@/api/usage"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { ImageSource } from "@/components/image-source"
import { UsageCell } from "@/components/usage-cell"
import { RowAction, tone } from "@/components/row-action"
import { OpenIn } from "@/components/open-in"

export function ServicesTab({ workspace }: { workspace: c.Workspace }) {
  const name = workspace.name
  const navigate = useNavigate()
  const usage = useUsage()
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })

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
          <TableHead>Source</TableHead>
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
              <SourceCell service={s} source={workspace.sources.find((src) => src.services.includes(s.name))} />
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
              {s.publicUrl && (
                <a
                  href={s.publicUrl}
                  target="_blank"
                  rel="noreferrer"
                  title={s.publicUrl}
                  className="block max-w-72 truncate text-sm hover:underline"
                >
                  {s.publicUrl.replace(/^https?:\/\//u, "")}
                </a>
              )}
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
        </div>
      </div>
    </div>
  )
}

function SourceCell({ service: s, source }: { service: c.ServiceState; source: c.Source | undefined }) {
  if (s.shared) {
    return <span className="text-xs text-muted-foreground">shared {s.shared}</span>
  }
  if (s.image) {
    return <ImageSource image={s.image} />
  }
  if (!source) {
    return null
  }

  return (
    <div className="flex items-center gap-2">
      <RepoAvatar remote={source.remote} name={source.repo} />
      <div className="min-w-0">
        <div className="max-w-40 truncate text-sm">{source.repo}</div>
        <div className="max-w-40 truncate text-xs text-muted-foreground">{source.ref}</div>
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
  const up = useAct(
    () => api.up(workspace, [s.name]),
    (r) => (r.failed.includes(s.name) ? `${s.name} failed` : `${s.name} is running`)
  )
  const down = useAct(
    () => api.down(workspace, [s.name]),
    () => `${s.name} stopped`
  )
  const restart = useAct(
    () => api.restart(workspace, s.name),
    (r) => (r.failed.includes(s.name) ? `${s.name} failed` : `${s.name} restarted`)
  )
  const busy = up.isPending || down.isPending || restart.isPending

  return (
    <div className="flex justify-end gap-1">
      {s.status === "running" ? (
        <>
          <RowAction
            label={`Restart ${s.name}`}
            tone={tone.restart}
            disabled={busy || Boolean(s.shared)}
            onClick={() => {
              restart.mutate()
            }}
          >
            <RotateCwIcon />
          </RowAction>
          <RowAction
            label={`Stop ${s.name}`}
            tone={tone.stop}
            disabled={busy}
            onClick={() => {
              down.mutate()
            }}
          >
            <SquareIcon />
          </RowAction>
        </>
      ) : (
        <RowAction
          label={`Start ${s.name}`}
          tone={tone.start}
          disabled={busy}
          onClick={() => {
            up.mutate()
          }}
        >
          <PlayIcon />
        </RowAction>
      )}
      <RowAction label={`Logs of ${s.name}`} tone={tone.logs} onClick={onLogs}>
        <ScrollTextIcon />
      </RowAction>
      <EnvDialog workspace={workspace} service={s.name} />
      {!s.shared && <OpenIn workspace={workspace} service={s.name} />}
    </div>
  )
}

/**
 * EnvDialog shows a service's resolved env, as `lo env`; secrets stay masked until revealed. labeled makes its button
 * an outlined "Env" button, as in a page's header, rather than a row's icon.
 */
export function EnvDialog({
  workspace,
  service,
  labeled = false,
}: {
  workspace: string
  service: string
  labeled?: boolean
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
      {labeled ? (
        // In a page's header the button stands with Open in and Start, so it reads like them.
        <DialogTrigger asChild>
          <Button variant="outline">
            <VariableIcon data-icon="inline-start" className={tone.env} />
            Env
          </Button>
        </DialogTrigger>
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>
            <DialogTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Env of ${service}`}
                className={cn(tone.env, "hover:bg-muted")}
              >
                <VariableIcon />
              </Button>
            </DialogTrigger>
          </TooltipTrigger>
          <TooltipContent>Env of {service}</TooltipContent>
        </Tooltip>
      )}
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Env of {service}</DialogTitle>
          <DialogDescription>What {service} starts with, references resolved.</DialogDescription>
        </DialogHeader>
        <Button
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => {
            setReveal(!reveal)
          }}
        >
          {reveal ? <EyeOffIcon data-icon="inline-start" /> : <EyeIcon data-icon="inline-start" />}
          {reveal ? "Mask secrets" : "Reveal secrets"}
        </Button>
        <Skeleton data={env.data} sample={sampleEnv} label="Loading the env">
          {(vars) => (
            // A plain scrolling box: Radix's ScrollArea takes its height from its parent, which a dialog does not
            // fix, so a long env ran past the dialog's bottom.
            <div className="max-h-[60vh] overflow-y-auto rounded-md border">
              <Table>
                <TableBody>
                  {vars.map((v) => (
                    <TableRow key={v.name}>
                      <TableCell className="font-mono text-xs">{v.name}</TableCell>
                      <TableCell className="font-mono text-xs break-all whitespace-normal">{v.value}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}
