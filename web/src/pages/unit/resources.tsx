import { Link } from "@tanstack/react-router"

import type * as c from "@/api/contract"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

/**
 * UsesTab is what a service is connected to: every resource its env refers to or it mounts, the variables or the
 * path it reaches each through, and how each is doing. Volumes run nothing, so they show where they are mounted.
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
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Through</TableHead>
          <TableHead>Status</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {uses.map((u) => {
          const r = workspace.resources.find((x) => x.name === u.resource)
          const volume = r?.kind === "volume"

          return (
            <TableRow key={u.resource}>
              <TableCell>
                <div className="flex items-center gap-2.5">
                  <FrameworkLogo framework={r?.kind} />
                  <div className="min-w-0">
                    {r && !volume ? (
                      <Link
                        to="/workspaces/$name/units/$unit"
                        params={{ name: workspace.name, unit: u.resource }}
                        className="font-medium hover:underline"
                      >
                        {u.resource}
                      </Link>
                    ) : (
                      <div className="font-medium">{u.resource}</div>
                    )}
                    <div className="text-xs text-muted-foreground">{frameworkLabel(r?.kind)}</div>
                  </div>
                </div>
              </TableCell>
              <TableCell>
                <Through use={u} />
              </TableCell>
              <TableCell>
                {volume ? (
                  <span className="text-sm text-muted-foreground">data kept</span>
                ) : (
                  <StatusBadge status={r?.status ?? "missing"} />
                )}
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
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

/** Through is how a service reaches a resource: the env variables that read it, and where it mounts a volume. */
function Through({ use: u }: { use: c.ResourceUse }) {
  return (
    <div className="flex flex-col gap-0.5">
      {u.vars?.map((v) => (
        <span key={v.name} className="flex items-baseline gap-2">
          <code className="font-mono text-xs">{v.name}</code>
          <span className="text-xs text-muted-foreground">{`\${${u.resource}.${v.attr}}`}</span>
        </span>
      ))}
      {u.mount && (
        <span className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">mounted at</span>
          <code className="font-mono text-xs">{u.mount}</code>
        </span>
      )}
    </div>
  )
}
