import { Link, useNavigate } from "@tanstack/react-router"
import { EllipsisIcon, PlayIcon, SquareIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { frameworkLabel } from "@/components/framework-logo"
import { UnitLogos } from "@/components/unit-logos"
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
import { TableCell, TableRow } from "@/components/ui/table"
import { useWorkspaceActions } from "@/features/workspaces/api/workspaces"
import { RemoveWorkspace } from "@/features/workspaces/components/remove-workspace-dialog"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"

/** refs names the branches a workspace runs other than the template's default, or the default. */
function refs(w: c.Workspace) {
  const chosen = new Set(w.sources.filter((s) => s.chosenBy !== "default").map((s) => s.ref))

  return chosen.size > 0 ? [...chosen].join(", ") : (w.sources[0]?.ref ?? "no sources")
}

interface WorkspaceRow {
  usage: UsageRow
  workspace: c.Workspace
}

const columns: ColumnSpec<WorkspaceRow>[] = [
  { id: "name", header: "Name", sort: { by: "name", value: (r) => r.workspace.name } },
  { id: "services", header: "Services", sort: { by: "number", value: (r) => r.workspace.services.length } },
  { id: "status", header: "Status", sort: { by: "status", value: (r) => r.workspace.status } },
  ...usageColumns<WorkspaceRow>((r) => r.usage),
]

const statusFacet: FacetSpec<WorkspaceRow> = {
  id: "status",
  label: "Status",
  all: "All statuses",
  value: (r) => r.workspace.status,
  status: true,
}

const templateFacet: FacetSpec<WorkspaceRow> = {
  id: "template",
  label: "Template",
  all: "All templates",
  value: (r) => r.workspace.template,
}

const search = { placeholder: "Search workspaces", text: (r: WorkspaceRow) => r.workspace.name }

/**
 * WorkspaceTable is the table of workspaces with their services, status and usage, wherever they are listed. Where
 * all of them are from one template, showTemplate is false and there is no menu to choose one.
 */
export function WorkspaceTable({
  workspaces,
  showTemplate = true,
}: {
  workspaces: c.Workspace[]
  showTemplate?: boolean
}) {
  const usage = useUsage()
  const navigate = useNavigate()

  return (
    <DataTable
      data={workspaces.map((workspace) => ({
        workspace,
        usage: usageOf((metric) => usage.owners([workspace.id], metric)),
      }))}
      columns={columns}
      search={search}
      facets={showTemplate ? [statusFacet, templateFacet] : [statusFacet]}
      rowId={(r) => r.workspace.id}
      defaultSort={{ id: "name", desc: false }}
      noun="workspaces"
      actions
      renderRow={(r) => {
        const w = r.workspace

        return (
          <TableRow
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
            <UsageCells row={r.usage} />
            <TableCell onClick={stopRowClick}>
              <WorkspaceMenu workspace={w} />
            </TableCell>
          </TableRow>
        )
      }}
    />
  )
}

/** ServiceLogos shows each service's framework with a dot for its status, and how many run. */
function ServiceLogos({ services }: { services: c.ServiceState[] }) {
  const running = services.filter((s) => s.status === "running").length

  return (
    <UnitLogos
      items={services.map((s) => ({
        key: s.name,
        label: `${s.name} · ${frameworkLabel(s.framework, s.run)} · ${s.status}`,
        framework: s.framework,
        run: s.run,
        status: s.status,
      }))}
      count={`${String(running)}/${String(services.length)}`}
    />
  )
}

function WorkspaceMenu({ workspace }: { workspace: c.Workspace }) {
  const [removing, setRemoving] = useState(false)
  const { up, down } = useWorkspaceActions(workspace.name)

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
                up.mutate()
              }}
            >
              <PlayIcon />
              Up
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() => {
                down.mutate()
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
