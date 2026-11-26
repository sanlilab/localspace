import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { stopRowClick } from "@/lib/rows"
import {
  BoxesIcon,
  EllipsisIcon,
  PlayIcon,
  SquareIcon,
  Trash2Icon,
} from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { Confirm } from "@/components/confirm"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { useAct } from "@/lib/act"
import { cn } from "@/lib/utils"
import { useUsage } from "@/api/usage"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { CPUCell, MemoryCell, UsageOverview } from "@/components/usage-cards"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"

export function WorkspacesPage() {
  const workspaces = useQuery({
    queryKey: keys.workspaces,
    queryFn: api.workspaces,
  })
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })

  return (
    <>
      <UsageOverview
        workspaces={workspaces.data ?? []}
        shared={shared.data ?? []}
      />
      <Card>
        <CardHeader>
          <CardTitle>Workspaces</CardTitle>
          <CardDescription>
            Every copy of a template on this machine, from the CLI or from here.
            Usage is sampled every 2 s; charts show the last 2 minutes.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {workspaces.data === undefined ? (
            <Skeleton className="h-24" />
          ) : workspaces.data.length === 0 ? (
            <NoWorkspaces />
          ) : (
            <WorkspaceTable workspaces={workspaces.data} />
          )}
        </CardContent>
      </Card>
      {shared.data !== undefined && shared.data.length > 0 && (
        <SharedCard instances={shared.data} />
      )}
    </>
  )
}

function NoWorkspaces() {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <BoxesIcon />
        </EmptyMedia>
        <EmptyTitle>No workspaces yet</EmptyTitle>
        <EmptyDescription>
          Create one with New workspace, or run <code>lo new</code>.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}

/** refs names the branches a workspace runs other than the template's default, or the default. */
function refs(w: c.Workspace) {
  const chosen = new Set(
    w.sources.filter((s) => s.chosenBy !== "default").map((s) => s.ref)
  )

  return chosen.size > 0
    ? [...chosen].join(", ")
    : (w.sources[0]?.ref ?? "no sources")
}

function WorkspaceTable({ workspaces }: { workspaces: c.Workspace[] }) {
  const usage = useUsage()
  const navigate = useNavigate()
  const memoryMax = usage.latest?.host.memoryTotal ?? 0

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Services</TableHead>
          <TableHead>Status</TableHead>
          <TableHead>CPU</TableHead>
          <TableHead>Memory</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspaces.map((w) => (
          <TableRow
            key={w.id}
            className="cursor-pointer"
            onClick={() => {
              void navigate({
                to: "/workspaces/$name",
                params: { name: w.name },
              })
            }}
          >
            <TableCell>
              <Link
                to="/workspaces/$name"
                params={{ name: w.name }}
                className="font-medium hover:underline"
              >
                {w.name}
              </Link>
              <div className="max-w-64 truncate text-xs text-muted-foreground">
                {w.template} · {refs(w)}
              </div>
            </TableCell>
            <TableCell>
              <ServiceLogos services={w.services} />
            </TableCell>
            <TableCell>
              <StatusBadge status={w.status} />
            </TableCell>
            <TableCell>
              <CPUCell series={usage.owners([w.id], "cpu")} />
            </TableCell>
            <TableCell>
              <MemoryCell
                series={usage.owners([w.id], "memory")}
                max={memoryMax}
              />
            </TableCell>
            <TableCell onClick={stopRowClick}>
              <WorkspaceMenu workspace={w} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

const dot: Record<string, string> = {
  running: "bg-emerald-500",
  starting: "bg-amber-500",
  failed: "bg-destructive",
  exited: "bg-destructive",
}

/** ServiceLogos shows each service's framework with a dot for its status, and how many run. */
function ServiceLogos({ services }: { services: c.ServiceState[] }) {
  const running = services.filter((s) => s.status === "running").length

  return (
    <div className="flex items-center gap-1.5">
      {services.map((s) => (
        <Tooltip key={s.name}>
          <TooltipTrigger asChild>
            <span className="relative">
              <FrameworkLogo framework={s.framework} run={s.run} />
              <span
                className={cn(
                  "absolute -right-0.5 -bottom-0.5 size-2 rounded-full ring-2 ring-background",
                  dot[s.status] ?? "bg-muted-foreground"
                )}
              />
            </span>
          </TooltipTrigger>
          <TooltipContent>
            {s.name} · {frameworkLabel(s.framework, s.run)} · {s.status}
          </TooltipContent>
        </Tooltip>
      ))}
      <span className="ml-1 text-xs text-muted-foreground tabular-nums">
        {running}/{services.length}
      </span>
    </div>
  )
}

function WorkspaceMenu({ workspace }: { workspace: c.Workspace }) {
  const [removing, setRemoving] = useState(false)
  const up = useAct(api.up, (r) =>
    r.failed.length > 0
      ? `${r.workspace.name}: ${r.failed.join(", ")} failed`
      : `${r.workspace.name} is up`
  )
  const down = useAct(api.down, (w) => `${w.name} is down`)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Actions of ${workspace.name}`}
          >
            <EllipsisIcon />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuGroup>
            <DropdownMenuItem
              onSelect={() => {
                up.mutate(workspace.name)
              }}
            >
              <PlayIcon />
              Up
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() => {
                down.mutate(workspace.name)
              }}
            >
              <SquareIcon />
              Down
            </DropdownMenuItem>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem
              variant="destructive"
              onSelect={() => {
                setRemoving(true)
              }}
            >
              <Trash2Icon />
              Remove
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <RemoveWorkspace
        name={workspace.name}
        open={removing}
        onOpenChange={setRemoving}
      />
    </>
  )
}

interface RemoveProps {
  name: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onRemoved?: () => void
}

/** RemoveWorkspace confirms `lo rm`, and offers --force when a worktree holds unsaved work. */
export function RemoveWorkspace({ name, onRemoved, ...control }: RemoveProps) {
  return (
    <Confirm
      {...control}
      title={`Remove ${name}?`}
      description="It stops its services, drops its resources and their data, and removes the worktrees it owns."
      action="Remove"
      run={async (force) => {
        const r = await api.remove(name, force)
        onRemoved?.()

        return `${r.workspace} removed`
      }}
    />
  )
}

function SharedCard({ instances }: { instances: c.SharedInstance[] }) {
  const usage = useUsage()
  const memoryMax = usage.latest?.host.memoryTotal ?? 0

  return (
    <Card>
      <CardHeader>
        <CardTitle>Shared instances</CardTitle>
        <CardDescription>
          Services that several workspaces use at the same ref.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Instance</TableHead>
              <TableHead>CPU</TableHead>
              <TableHead>Memory</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Used by</TableHead>
              <TableHead>URL</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {instances.map((s) => {
              const name = `${s.service}@${s.ref}`

              return (
                <TableRow key={s.id}>
                  <TableCell className="font-medium">{name}</TableCell>
                  <TableCell>
                    <CPUCell series={usage.owners([s.id], "cpu")} />
                  </TableCell>
                  <TableCell>
                    <MemoryCell
                      series={usage.owners([s.id], "memory")}
                      max={memoryMax}
                    />
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={s.status} />
                  </TableCell>
                  <TableCell>{s.users.join(", ") || "nobody"}</TableCell>
                  <TableCell>
                    {s.publicUrl ? (
                      <a
                        href={s.publicUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="hover:underline"
                      >
                        {s.publicUrl}
                      </a>
                    ) : null}
                  </TableCell>
                  <TableCell>
                    <Confirm
                      title={`Remove ${name}?`}
                      description="It stops the instance, drops its resources and removes the worktrees it owns."
                      action="Remove"
                      run={async (force) => {
                        await api.removeShared(name, force)

                        return `${name} removed`
                      }}
                      trigger={
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Remove ${name}`}
                        >
                          <Trash2Icon />
                        </Button>
                      }
                    />
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}
