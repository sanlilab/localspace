import { Link, useNavigate } from "@tanstack/react-router"
import { EllipsisIcon, PlayIcon, SquareIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { useTableSearch } from "@/components/data-table/search"
import { frameworkLabel, remoteLogo } from "@/components/framework-logo"
import { remoteLabel } from "@/components/remote"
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
import { Tag } from "@/components/tone-tag"
import { ContextActions } from "@/features/workspaces/components/context-actions.container"
import { changedFields } from "@/features/workspaces/components/restart-mark"
import { RemoveWorkspace } from "@/features/workspaces/components/remove-workspace-dialog"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"
import { workspaceActions } from "@/utils/status"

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

const contextFacet: FacetSpec<WorkspaceRow> = {
  id: "context",
  label: "Context",
  all: "All contexts",
  value: (r) => r.workspace.context,
}

/** The menus of every workspace, and those of the workspaces of one template. */
const allFacets = [statusFacet, templateFacet]
const allFacetsWithContext = [...allFacets, contextFacet]
const templateFacets = [statusFacet]

const search = { placeholder: "Search workspaces", text: (r: WorkspaceRow) => r.workspace.name }

/**
 * WorkspaceTable is the table of workspaces with their services, status and usage, wherever they are listed. Where
 * all of them are from one template, showTemplate is false and there is no menu to choose one. Once a workspace has a
 * context there is a menu of those too, and buttons for the one chosen.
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
  const context = useTableSearch().get("context")
  const together = workspaces.filter((w) => w.context !== undefined && w.context === context)
  const contexts = workspaces.some((w) => w.context !== undefined)

  return (
    <DataTable
      data={workspaces.map((workspace) => ({
        workspace,
        usage: usageOf((metric) => usage.owners([workspace.id], metric)),
      }))}
      columns={columns}
      search={search}
      facets={showTemplate ? (contexts ? allFacetsWithContext : allFacets) : templateFacets}
      tools={
        showTemplate && context !== undefined && together.length > 0 ? (
          <ContextActions key={context} context={context} workspaces={together} />
        ) : undefined
      }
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
                {w.context !== undefined && ` · ${w.context}`}
              </div>
              <StaleServices workspace={w} />
            </TableCell>
            <TableCell>
              <ServiceLogos workspace={w} />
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

/** StaleServices marks the services that started with other values than their template gives them now; a restart fixes them. */
function StaleServices({ workspace: w }: { workspace: c.Workspace }) {
  const stale = w.services.filter((s) => changedFields(s).length > 0).map((s) => s.name)

  return stale.length > 0 ? (
    <div className="mt-1">
      <Tag tone="amber">restart required: {stale.join(", ")}</Tag>
    </div>
  ) : null
}

/**
 * ServiceLogos shows each service's framework with a dot for its status, and how many run here. A unit that runs
 * elsewhere is a cloud, with its remote's status; a resource that runs elsewhere and a remote of the template come
 * after the services.
 */
function ServiceLogos({ workspace: w }: { workspace: c.Workspace }) {
  const items = [
    ...w.services.map((s) => unitLogo(s.name, s.remote, s.framework, s.run, s.status)),
    ...w.resources.flatMap((r) => (r.remote ? [unitLogo(r.name, r.remote, r.kind, undefined, r.status)] : [])),
    ...(w.external ?? []).map((r) => unitLogo(r.name ?? r.url, r, undefined, undefined, r.status)),
  ]
  // The count is of the services that run here: what runs elsewhere is not up or down on this machine.
  const here = w.services.filter((s) => !s.remote)
  const running = here.filter((s) => s.status === "running").length

  return <UnitLogos items={items} count={`${String(running)}/${String(here.length)}`} />
}

/** unitLogo is a service, resource or remote in the row of logos. */
function unitLogo(
  name: string,
  remote: c.RemoteUnit | undefined,
  framework: string | undefined,
  run: string | undefined,
  status: string
) {
  return {
    key: name,
    label: remote
      ? `${name} · ${remoteLabel(remote)} · ${status}`
      : `${name} · ${frameworkLabel(framework, run)} · ${status}`,
    framework: remote ? remoteLogo : framework,
    run,
    status,
  }
}

function WorkspaceMenu({ workspace }: { workspace: c.Workspace }) {
  const [removing, setRemoving] = useState(false)
  const { up, down } = useWorkspaceActions(workspace.name)
  const offers = workspaceActions(workspace.status)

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
            {offers.up && (
              <DropdownMenuItem
                onSelect={() => {
                  up.mutate()
                }}
              >
                <PlayIcon />
                Up
              </DropdownMenuItem>
            )}
            {offers.down && (
              <DropdownMenuItem
                onSelect={() => {
                  down.mutate()
                }}
              >
                <SquareIcon />
                Down
              </DropdownMenuItem>
            )}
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
