import { Link } from "@tanstack/react-router"

import type * as c from "@/types/api"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ResourcesTab } from "@/features/workspaces/components/resources-tab"
import { Through } from "@/features/workspaces/components/resource-through"

/**
 * UsesTab is what a service is connected to: the workspace's resources tables narrowed to the resources its env
 * refers to or it mounts, with the variables each is reached through.
 */
export function UsesTab({ workspace, service }: { workspace: c.Workspace; service: c.ServiceState }) {
  const uses = service.uses ?? []

  if (uses.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No resources</EmptyTitle>
          <EmptyDescription>
            {service.name} refers to no database, cache or volume in its env, and mounts none.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <ResourcesTab
      workspace={workspace}
      resources={workspace.resources.filter((r) => uses.some((u) => u.resource === r.name))}
      uses={uses}
    />
  )
}

/** UsedByTab is the other side of UsesTab: the services that reach a resource, through what, and how each is doing. */
export function UsedByTab({ workspace, resource }: { workspace: c.Workspace; resource: c.ResourceState }) {
  const users = workspace.services.flatMap((s) => {
    const use = s.uses?.find((u) => u.resource === resource.name)

    return use ? [{ service: s, use }] : []
  })

  if (users.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No services</EmptyTitle>
          <EmptyDescription>No service refers to {resource.name} in its env or mounts it.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Service</TableHead>
          <TableHead>Through</TableHead>
          <TableHead>Status</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {users.map(({ service: s, use }) => (
          <TableRow key={s.name}>
            <TableCell>
              <div className="flex items-center gap-2.5">
                <ServiceLogo framework={s.framework} run={s.run} />
                <div className="min-w-0">
                  <Link
                    to="/workspaces/$name/units/$unit"
                    params={{ name: workspace.name, unit: s.name }}
                    className="font-medium hover:underline"
                  >
                    {s.name}
                  </Link>
                  <div className="text-xs text-muted-foreground">{frameworkLabel(s.framework, s.run)}</div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              <Through use={use} />
            </TableCell>
            <TableCell>
              <StatusBadge status={s.status} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
