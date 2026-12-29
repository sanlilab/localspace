import { useNavigate } from "@tanstack/react-router"
import { Trash2Icon } from "lucide-react"

import { sharedName } from "@/api/workspaces"
import { DataTable, type ColumnSpec } from "@/components/data-table/data-table"
import { Confirm } from "@/components/confirm-dialog"
import { useTellKept } from "@/components/kept-worktrees.provider"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { UsageCells, usageColumns, usageOf, type UsageRow } from "@/features/workspaces/components/usage-cell"
import { removedMessage, removeSharedInstance } from "@/features/workspaces/api/workspaces"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"

interface SharedRow {
  usage: UsageRow
  instance: c.SharedInstance
  name: string
}

const columns: ColumnSpec<SharedRow>[] = [
  { id: "name", header: "Instance", sort: { by: "name", value: (r) => r.name } },
  { id: "users", header: "Used by", sort: { by: "number", value: (r) => r.instance.users.length } },
  { id: "status", header: "Status", sort: { by: "status", value: (r) => r.instance.status } },
  ...usageColumns<SharedRow>((r) => r.usage),
]

const search = { placeholder: "Search instances", text: (r: SharedRow) => r.name }

/**
 * SharedCard lists the shared instances: each with its logo, who uses it, its status and usage, and Remove; a row opens
 * the service's page in the first workspace that uses it.
 */
export function SharedCard({ instances }: { instances: c.SharedInstance[] }) {
  const usage = useUsage()
  const navigate = useNavigate()
  const tellKept = useTellKept()

  return (
    <Card>
      <CardHeader>
        <CardTitle>Shared instances</CardTitle>
        <CardDescription>Services that several workspaces use at the same ref.</CardDescription>
      </CardHeader>
      <CardContent className="card-flush">
        <DataTable
          data={instances.map((instance) => ({
            instance,
            name: sharedName(instance),
            usage: usageOf((metric) => usage.owners([instance.id], metric)),
          }))}
          columns={columns}
          search={search}
          rowId={(r) => r.instance.id}
          defaultSort={{ id: "name", desc: false }}
          noun="instances"
          prefix="shared"
          actions
          renderRow={(r) => {
            const s = r.instance
            // An instance has no page of its own: it opens as the service of the first workspace that uses it.
            const user = s.users.at(0)

            return (
              <TableRow
                className={user === undefined ? undefined : "cursor-pointer"}
                onClick={() => {
                  if (user !== undefined) {
                    void navigate({ to: "/workspaces/$name/units/$unit", params: { name: user, unit: s.service } })
                  }
                }}
              >
                <TableCell>
                  <UnitCell framework={s.framework} run={s.run} name={s.service} details={[s.ref]} />
                </TableCell>
                <TableCell className={s.users.length === 0 ? "text-muted-foreground" : undefined}>
                  {s.users.join(", ") || "nobody"}
                </TableCell>
                <TableCell>
                  <StatusBadge status={s.status} />
                </TableCell>
                <UsageCells row={r.usage} />
                <TableCell onClick={stopRowClick}>
                  <Confirm
                    title={`Remove ${r.name}?`}
                    description="It stops the instance, drops its resources and removes the worktrees that only it uses."
                    action="Remove"
                    run={async (force) => {
                      const removal = await removeSharedInstance(r.name, force)
                      tellKept(removal)

                      return removedMessage(removal)
                    }}
                    trigger={
                      <Button variant="ghost" size="icon-sm" aria-label={`Remove ${r.name}`}>
                        <Trash2Icon />
                      </Button>
                    }
                  />
                </TableCell>
              </TableRow>
            )
          }}
        />
      </CardContent>
    </Card>
  )
}
