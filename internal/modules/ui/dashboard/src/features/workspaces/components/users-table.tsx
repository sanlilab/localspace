import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { Link } from "@tanstack/react-router"

import type * as c from "@/types/api"
import { StatusBadge } from "@/components/status-badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ExternalCell, isExternalPart } from "@/components/remote"
import { UnitCell } from "@/components/unit-cell"
import { Through } from "@/features/workspaces/components/resource-through"

/**
 * Related is a service tied to the unit a table is about, and through what. service is missing for one that has no
 * state in the workspace yet, such as a shared service before its first start; order says how depends_on in the
 * template orders its start against the unit, such as "starts before api".
 */
export interface Related {
  name: string
  service?: c.ServiceState
  /** remote is a remote of the template that has no service here, such as a third party's API. */
  remote?: c.RemoteUnit
  use: c.ResourceUse
  order?: string
}

/** UsersTable lists the services tied to a unit, through what, and how each is doing. */
export function UsersTable({ workspace, users }: { workspace: c.Workspace; users: Related[] }) {
  const paged = usePaged(users)

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Service</TableHead>
            <TableHead>Through</TableHead>
            <TableHead>Status</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map(({ name, service: s, remote: top, use, order }) => (
            <TableRow key={name}>
              <TableCell>
                <UnitCell
                  framework={s?.framework}
                  run={s?.run}
                  remote={s?.remote ?? top}
                  details={[s?.shared && `shared ${s.shared}`]}
                  name={
                    s || top ? (
                      <Link
                        to="/workspaces/$name/units/$unit"
                        params={{ name: workspace.name, unit: name }}
                        className="hover:underline"
                      >
                        {name}
                      </Link>
                    ) : (
                      name
                    )
                  }
                />
              </TableCell>
              <TableCell>
                <div className="flex flex-col gap-1">
                  <Through use={use} />
                  {top && isExternalPart(top) && <ExternalCell remote={top} />}
                  {order !== undefined && (
                    <span className="flex items-baseline gap-2">
                      <code className="font-mono text-xs">depends_on</code>
                      <span className="text-xs text-muted-foreground">{order}</span>
                    </span>
                  )}
                </div>
              </TableCell>
              <TableCell>
                <StatusBadge status={top?.status ?? s?.status ?? "not started"} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="services" />
    </>
  )
}

/** ExternalUsersTable lists the services of other workspaces that reach a service through an external part. */
export function ExternalUsersTable({ users }: { users: c.ExternalUser[] }) {
  const paged = usePaged(users)

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Service in another workspace</TableHead>
            <TableHead>Through</TableHead>
            <TableHead>Status</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((u) => (
            <TableRow key={`${u.workspace}/${u.service}/${u.part}`}>
              <TableCell>
                <Link
                  to="/workspaces/$name/units/$unit"
                  params={{ name: u.workspace, unit: u.service }}
                  className="font-medium hover:underline"
                >
                  {u.workspace}/{u.service}
                </Link>
              </TableCell>
              <TableCell>
                <span className="flex items-baseline gap-2">
                  <span className="text-xs text-muted-foreground">reads external part</span>
                  <code className="font-mono text-xs">{u.part}</code>
                </span>
              </TableCell>
              <TableCell>
                <StatusBadge status={u.running ? "running" : "stopped"} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="services" />
    </>
  )
}
