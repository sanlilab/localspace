import { Link } from "@tanstack/react-router"

import type * as c from "@/api/contract"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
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
