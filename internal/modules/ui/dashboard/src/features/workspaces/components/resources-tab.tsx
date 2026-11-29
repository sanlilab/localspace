import { useNavigate } from "@tanstack/react-router"
import { useState } from "react"

import { useSharedInstances } from "@/api/workspaces"
import { resetResource, useDataSizes } from "@/features/workspaces/api/workspaces"
import type * as c from "@/types/api"
import { useUsage } from "@/lib/usage"
import { Confirm } from "@/components/confirm-dialog"
import { StatusBadge } from "@/components/status-badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ResourceActions, ResourceName } from "@/features/workspaces/components/resource-actions"
import { DataSize } from "@/features/workspaces/components/data-size"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { Through } from "@/features/workspaces/components/resource-through"
import { VolumesTable } from "@/features/workspaces/components/volumes-table"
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
  const navigate = useNavigate()
  const shared = useSharedInstances()
  const sizes = useDataSizes(workspace.name)
  const [resetting, setResetting] = useState<string | null>(null)

  const ownerOf = (r: c.ResourceState) =>
    r.shared ? (shared.data?.find((i) => `${i.service}@${i.ref}` === r.shared)?.id ?? "") : workspace.id
  const open = (unit: string, tab?: string) => {
    void navigate({
      to: "/workspaces/$name/units/$unit",
      params: { name: workspace.name, unit },
      search: { tab },
    })
  }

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
                <TableCell>
                  <UsageCell series={usage.unit(ownerOf(r), r.name, "cpu")} />
                </TableCell>
                <TableCell>
                  <UsageCell series={usage.unit(ownerOf(r), r.name, "memory")} />
                </TableCell>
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
      <Confirm
        open={resetting !== null}
        onOpenChange={(o) => {
          if (!o) {
            setResetting(null)
          }
        }}
        title={`Reset ${resetting ?? ""}?`}
        description={
          resettingVolume
            ? "It empties the volume and unpacks its seed archive again, if it has one; everything written to it is lost."
            : "It re-creates the resource from its seed; everything written to it is lost."
        }
        action="Reset"
        run={async () => {
          const name = resetting ?? ""
          await resetResource(workspace.name, name)

          return `${name} reset from its seed`
        }}
      />
    </>
  )
}
