import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import {
  EyeIcon,
  EyeOffIcon,
  PlayIcon,
  RotateCwIcon,
  ScrollTextIcon,
  SquareIcon,
  VariableIcon,
} from "lucide-react"
import { useState, type ReactNode } from "react"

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
import { stopRowClick } from "@/lib/rows"
import { cn } from "@/lib/utils"
import { useUsage } from "@/api/usage"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { CPUCell, MemoryCell } from "@/components/usage-cards"

export function ServicesTab({ workspace }: { workspace: c.Workspace }) {
  const name = workspace.name
  const navigate = useNavigate()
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
  const restart = useAct(
    (svc: string) => api.restart(name, svc),
    (r, svc) => (r.failed.includes(svc) ? `${svc} failed` : `${svc} restarted`)
  )
  const busy = up.isPending || down.isPending || restart.isPending

  // A shared service's usage is its shared instance's, which the instance list names.
  const ownerOf = (s: c.ServiceState) =>
    s.shared
      ? (shared.data?.find((i) => `${i.service}@${i.ref}` === s.shared)?.id ??
        "")
      : workspace.id
  const hostMemory = usage.latest?.host.memoryTotal ?? 0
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
        {workspace.services.map((s) => {
          const source = workspace.sources.find((src) =>
            src.services.includes(s.name)
          )

          return (
            <TableRow
              key={s.name}
              className="cursor-pointer"
              onClick={() => {
                open(s.name)
              }}
            >
              <TableCell>
                <div className="flex items-center gap-2.5">
                  <ServiceLogo framework={s.framework} run={s.run} />
                  <div className="min-w-0">
                    <div className="font-medium">{s.name}</div>
                    <div
                      className="max-w-56 truncate text-xs text-muted-foreground"
                      title={s.command}
                    >
                      {frameworkLabel(s.framework, s.run)}
                      {s.hostPort ? ` · :${String(s.hostPort)}` : ""}
                      {s.command && s.run === "process"
                        ? ` · ${s.command}`
                        : ""}
                    </div>
                  </div>
                </div>
              </TableCell>
              <TableCell>
                {s.shared ? (
                  <span className="text-xs text-muted-foreground">
                    shared {s.shared}
                  </span>
                ) : (
                  source && (
                    <div className="flex items-center gap-2">
                      <RepoAvatar remote={source.remote} name={source.repo} />
                      <div className="min-w-0">
                        <div className="max-w-40 truncate text-sm">
                          {source.repo}
                        </div>
                        <div className="max-w-40 truncate text-xs text-muted-foreground">
                          {source.ref}
                        </div>
                      </div>
                    </div>
                  )
                )}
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
              <TableCell onClick={stopRowClick}>
                {s.publicUrl && (
                  <a
                    href={s.publicUrl}
                    target="_blank"
                    rel="noreferrer"
                    title={s.publicUrl}
                    className="block max-w-72 truncate text-sm hover:underline"
                  >
                    {s.publicUrl.replace(/^https?:\/\//, "")}
                  </a>
                )}
              </TableCell>
              <TableCell onClick={stopRowClick}>
                <div className="flex justify-end gap-1">
                  {s.status === "running" ? (
                    <>
                      <Action
                        label={`Restart ${s.name}`}
                        tone="text-amber-600"
                        disabled={busy || Boolean(s.shared)}
                        onClick={() => {
                          restart.mutate(s.name)
                        }}
                      >
                        <RotateCwIcon />
                      </Action>
                      <Action
                        label={`Stop ${s.name}`}
                        tone="text-red-600"
                        disabled={busy}
                        onClick={() => {
                          down.mutate(s.name)
                        }}
                      >
                        <SquareIcon />
                      </Action>
                    </>
                  ) : (
                    <Action
                      label={`Start ${s.name}`}
                      tone="text-emerald-600"
                      disabled={busy}
                      onClick={() => {
                        up.mutate(s.name)
                      }}
                    >
                      <PlayIcon />
                    </Action>
                  )}
                  <Action
                    label={`Logs of ${s.name}`}
                    tone="text-sky-600"
                    onClick={() => {
                      open(s.name, "logs")
                    }}
                  >
                    <ScrollTextIcon />
                  </Action>
                  <EnvDialog workspace={name} service={s.name} />
                </div>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

/** Action is a row's icon button with its name as a tooltip; tone colors it by what it does. */
function Action(props: {
  label: string
  tone: string
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={props.label}
          className={cn(props.tone, "hover:bg-muted")}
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
export function EnvDialog({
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
              className="text-violet-600 hover:bg-muted"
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
