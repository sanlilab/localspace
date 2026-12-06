import { useState } from "react"

import { useOwnerId } from "@/api/workspaces"
import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { useDataSizes } from "@/features/workspaces/api/workspaces"
import type * as c from "@/types/api"
import { useUsage } from "@/lib/usage"
import { NoUsageCells, RemoteLink } from "@/components/remote"
import { StatusBadge } from "@/components/status-badge"
import { TableCell, TableRow } from "@/components/ui/table"
import { ResourceActions, ResourceName } from "@/features/workspaces/components/resource-actions"
import { DataSize } from "@/features/workspaces/components/data-size"
import { ResetResource } from "@/features/workspaces/components/reset-resource"
import { SnapshotsSection } from "@/features/workspaces/components/snapshots-section"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { Through } from "@/features/workspaces/components/resource-through"
import { useOpenUnit } from "@/features/workspaces/hooks/use-open-unit"
import { stopRowClick } from "@/utils/rows"

/** isolationLabel says where a resource's data lives. */
function isolationLabel(r: c.ResourceState) {
  if (r.shared) {
    return `shared ${r.shared}`
  }

  return r.isolation === "database" ? "database on a shared server" : "own container"
}

/** RunsIn is where a resource runs: its remote, the services that mount a volume, or where its data lives. */
function RunsIn({ resource: r }: { resource: c.ResourceState }) {
  if (r.remote) {
    return <RemoteLink remote={r.remote} />
  }

  if (r.kind !== "volume") {
    return isolationLabel(r)
  }

  if (r.mountedBy === undefined || r.mountedBy.length === 0) {
    return "mounted in no service"
  }

  return r.mountedBy.map((m) => (
    <div key={m.service} className="flex items-baseline gap-2">
      <span className="font-medium text-foreground">{m.service}</span>
      <span className="font-mono text-xs">{m.path}</span>
    </div>
  ))
}

interface ResourceRow {
  usage: UsageRow
  resource: c.ResourceState
  /** bytes is what the resource's volumes hold, once measured, and nothing for one that has none to measure. */
  bytes: number | undefined
}

const nameColumn: ColumnSpec<ResourceRow> = {
  id: "name",
  header: "Resource",
  sort: { by: "name", value: (r) => r.resource.name },
}
const throughColumn: ColumnSpec<ResourceRow> = { id: "through", header: "Through" }
const restColumns: ColumnSpec<ResourceRow>[] = [
  { id: "isolation", header: "Runs in" },
  { id: "status", header: "Status", sort: { by: "status", value: (r) => r.resource.status } },
  ...usageColumns<ResourceRow>((r) => r.usage),
  { id: "data", header: "Data", sort: { by: "number", value: (r) => r.bytes } },
]
const columns = [nameColumn, ...restColumns]
const columnsWithUses = [nameColumn, throughColumn, ...restColumns]

const facets: FacetSpec<ResourceRow>[] = [
  { id: "status", label: "Status", all: "All statuses", value: (r) => r.resource.status, status: true },
]

const search = { placeholder: "Search resources", text: (r: ResourceRow) => r.resource.name }

interface ResourcesTabProps {
  workspace: c.Workspace
  /** resources are the ones listed; every resource of the workspace when omitted. */
  resources?: c.ResourceState[]
  /** uses, on a service's page, add how that service reaches each resource. */
  uses?: c.ResourceUse[]
}

/**
 * ResourcesTab is a workspace's resources, or a service's, in one table that the search and the filters narrow:
 * servers with their status and usage, and volumes with where they are mounted. Then the workspace's snapshots.
 */
export function ResourcesTab({ workspace, resources = workspace.resources, uses }: ResourcesTabProps) {
  const usage = useUsage()
  const ownerOf = useOwnerId(workspace.id)
  const open = useOpenUnit(workspace.name)
  const sizes = useDataSizes(workspace.name)
  const [resetting, setResetting] = useState<string | null>(null)

  const use = (r: c.ResourceState) => uses?.find((u) => u.resource === r.name)
  const resettingVolume = resources.some((r) => r.name === resetting && r.kind === "volume")

  return (
    <>
      <DataTable
        data={resources.map((resource) => ({
          resource,
          bytes: sizes.data?.find((d) => d.resource === resource.name)?.bytes,
          usage: usageOf((metric) => usage.unit(ownerOf(resource.shared), resource.name, metric)),
        }))}
        columns={uses ? columnsWithUses : columns}
        search={search}
        facets={facets}
        rowId={(r) => r.resource.name}
        defaultSort={{ id: "name", desc: false }}
        noun="resources"
        actions
        renderRow={(row) => {
          const r = row.resource
          // A volume holds data and runs nothing: no usage, logs or page of its own.
          const volume = r.kind === "volume"
          const plain = volume || Boolean(r.remote)

          return (
            <TableRow
              className={volume ? undefined : "cursor-pointer"}
              onClick={
                volume
                  ? undefined
                  : () => {
                      open(r.name)
                    }
              }
            >
              <TableCell>
                <ResourceName resource={r} />
              </TableCell>
              {uses && (
                <TableCell>
                  {/* A resource without a use lists nothing: Through of no variables and no mount. */}
                  <Through use={use(r) ?? { resource: r.name }} />
                </TableCell>
              )}
              <TableCell className="text-muted-foreground" onClick={r.remote ? stopRowClick : undefined}>
                <RunsIn resource={r} />
              </TableCell>
              <TableCell>
                <StatusBadge status={r.status} />
              </TableCell>
              {plain ? <NoUsageCells /> : <UsageCells row={row.usage} />}
              <TableCell>
                {r.remote ? (
                  <span className="text-muted-foreground">–</span>
                ) : (
                  <div className="flex flex-col">
                    {!(volume && r.shared) && <DataSize resource={r} sizes={sizes.data} loading={sizes.isPending} />}
                    {volume && (
                      <span className="text-xs text-muted-foreground">
                        {r.shared ? `shared with ${r.shared}` : "kept across down, removed with the workspace"}
                      </span>
                    )}
                  </div>
                )}
              </TableCell>
              <TableCell onClick={stopRowClick}>
                {!r.remote && (
                  <ResourceActions
                    resource={r}
                    onReset={() => {
                      setResetting(r.name)
                    }}
                    onOpen={(tab) => {
                      open(r.name, tab)
                    }}
                  />
                )}
              </TableCell>
            </TableRow>
          )
        }}
      />
      {/* A service's page lists the resources it reaches; snapshots belong to the whole workspace. */}
      {!uses && <SnapshotsSection workspace={workspace.name} resources={workspace.resources} />}
      <ResetResource
        workspace={workspace.name}
        resource={resetting ?? ""}
        volume={resettingVolume}
        open={resetting !== null}
        onOpenChange={(o) => {
          if (!o) {
            setResetting(null)
          }
        }}
      />
    </>
  )
}
