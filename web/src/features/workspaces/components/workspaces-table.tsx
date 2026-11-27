import { Link, useNavigate } from "@tanstack/react-router"
import { EllipsisIcon, PlayIcon, SquareIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { UnitAvatar, frameworkLabel } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { RemoveWorkspace } from "@/features/workspaces/components/remove-workspace-dialog"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { useAct } from "@/hooks/use-act"
import { api } from "@/lib/api-client"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"

/** refs names the branches a workspace runs other than the template's default, or the default. */
function refs(w: c.Workspace) {
  const chosen = new Set(w.sources.filter((s) => s.chosenBy !== "default").map((s) => s.ref))

  return chosen.size > 0 ? [...chosen].join(", ") : (w.sources[0]?.ref ?? "no sources")
}

/** WorkspaceTable is the table of workspaces with their services, status and usage, wherever they are listed. */
export function WorkspaceTable({ workspaces }: { workspaces: c.Workspace[] }) {
  const usage = useUsage()
  const navigate = useNavigate()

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
              <Link to="/workspaces/$name" params={{ name: w.name }} className="font-medium hover:underline">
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
              <UsageCell series={usage.owners([w.id], "cpu")} />
            </TableCell>
            <TableCell>
              <UsageCell series={usage.owners([w.id], "memory")} />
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

/** ServiceLogos shows each service's framework with a dot for its status, and how many run. */
function ServiceLogos({ services }: { services: c.ServiceState[] }) {
  const running = services.filter((s) => s.status === "running").length

  return (
    <div className="flex items-center gap-1">
      {services.map((s) => (
        <Tooltip key={s.name}>
          <TooltipTrigger asChild>
            <UnitAvatar framework={s.framework} run={s.run} status={s.status} />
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
    r.failed.length > 0 ? `${r.workspace.name}: ${r.failed.join(", ")} failed` : `${r.workspace.name} is up`
  )
  const down = useAct(api.down, (w) => `${w.name} is down`)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon-sm" aria-label={`Actions of ${workspace.name}`}>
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
      <RemoveWorkspace name={workspace.name} open={removing} onOpenChange={setRemoving} />
    </>
  )
}
