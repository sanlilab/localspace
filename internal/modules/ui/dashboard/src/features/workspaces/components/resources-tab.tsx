import { useState } from "react"

import { useOwnerId } from "@/api/workspaces"
import { useDataSizes } from "@/features/workspaces/api/workspaces"
import type * as c from "@/types/api"
import { useUsage } from "@/lib/usage"
import { StatusBadge } from "@/components/status-badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ResourceActions, ResourceName } from "@/features/workspaces/components/resource-actions"
import { DataSize } from "@/features/workspaces/components/data-size"
import { ResetResource } from "@/features/workspaces/components/reset-resource"
import { UsageCells } from "@/features/workspaces/components/usage-cell"
import { Through } from "@/features/workspaces/components/resource-through"
import { VolumesTable } from "@/features/workspaces/components/volumes-table"
import { useOpenUnit } from "@/features/workspaces/hooks/use-open-unit"
import { stopRowClick } from "@/utils/rows"

/** isolationLabel says where a resource's data lives. */
function isolationLabel(r: c.ResourceState) {
  if (r.shared) {
    return `shared ${r.shared}`
  }

  return r.isolation === "database" ? "database on a shared server" : "own container"
}

interface ResourcesTabProps {
  workspace: c.Workspace
  /** resources are the ones listed; every resource of the workspace when omitted. */
  resources?: c.ResourceState[]
  /** uses, on a service's page, add how that service reaches each resource. */
  uses?: c.ResourceUse[]
}

/** ResourcesTab is a workspace's resources, or a service's: servers with status and usage, then volumes. */
export function ResourcesTab({ workspace, resources = workspace.resources, uses }: ResourcesTabProps) {
  const usage = useUsage()
  const ownerOf = useOwnerId(workspace.id)
  const open = useOpenUnit(workspace.name)
  const sizes = useDataSizes(workspace.name)
  const [resetting, setResetting] = useState<string | null>(null)

  // Volumes hold data and run nothing: no status, usage or logs, so they get a table of their own.
  const servers = resources.filter((r) => r.kind !== "volume")
  const volumes = resources.filter((r) => r.kind === "volume")
  const use = (r: c.ResourceState) => uses?.find((u) => u.resource === r.name)
  const resettingVolume = volumes.some((v) => v.name === resetting)

  return (
    <>
      {(servers.length > 0 || volumes.length === 0) && (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Resource</TableHead>
              {uses && <TableHead>Through</TableHead>}
              <TableHead>Isolation</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>CPU</TableHead>
              <TableHead>Memory</TableHead>
              <TableHead>Data</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {servers.map((r) => (
              <TableRow
                key={r.name}
                className="cursor-pointer"
                onClick={() => {
                  open(r.name)
                }}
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
                <TableCell className="text-muted-foreground">{isolationLabel(r)}</TableCell>
                <TableCell>
                  <StatusBadge status={r.status} />
                </TableCell>
                <UsageCells series={(metric) => usage.unit(ownerOf(r.shared), r.name, metric)} />
                <TableCell>
                  <DataSize resource={r} sizes={sizes.data} loading={sizes.isPending} />
                </TableCell>
                <TableCell onClick={stopRowClick}>
                  <ResourceActions
                    resource={r}
                    onReset={() => {
                      setResetting(r.name)
                    }}
                    onOpen={(tab) => {
                      open(r.name, tab)
                    }}
                  />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {volumes.length > 0 && <VolumesTable workspace={workspace.name} volumes={volumes} onReset={setResetting} />}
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
