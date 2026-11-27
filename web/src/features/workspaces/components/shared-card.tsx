import { useNavigate } from "@tanstack/react-router"
import { Trash2Icon } from "lucide-react"

import { Confirm } from "@/components/confirm-dialog"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { removeSharedInstance } from "@/features/workspaces/api/workspaces"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"
import { stopRowClick } from "@/utils/rows"

/**
 * SharedCard lists the shared instances: each with its logo, who uses it, its status and usage, and Remove; a row opens
 * the service's page in the first workspace that uses it.
 */
export function SharedCard({ instances }: { instances: c.SharedInstance[] }) {
  const usage = useUsage()
  const navigate = useNavigate()

  return (
    <Card>
      <CardHeader>
        <CardTitle>Shared instances</CardTitle>
        <CardDescription>Services that several workspaces use at the same ref.</CardDescription>
      </CardHeader>
      <CardContent>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Instance</TableHead>
              <TableHead>Used by</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>CPU</TableHead>
              <TableHead>Memory</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {instances.map((s) => {
              const name = `${s.service}@${s.ref}`
              // An instance has no page of its own: it opens as the service of the first workspace that uses it.
              const user = s.users.at(0)

              return (
                <TableRow
                  key={s.id}
                  className={user === undefined ? undefined : "cursor-pointer"}
                  onClick={() => {
                    if (user !== undefined) {
                      void navigate({ to: "/workspaces/$name/units/$unit", params: { name: user, unit: s.service } })
                    }
                  }}
                >
                  <TableCell>
                    <div className="flex items-center gap-2.5">
                      <ServiceLogo framework={s.framework} run={s.run} />
                      <div className="min-w-0">
                        <div className="font-medium">{s.service}</div>
                        <div className="text-xs text-muted-foreground">
                          {frameworkLabel(s.framework, s.run)} · {s.ref}
                        </div>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className={s.users.length === 0 ? "text-muted-foreground" : undefined}>
                    {s.users.join(", ") || "nobody"}
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={s.status} />
                  </TableCell>
                  <TableCell>
                    <UsageCell series={usage.owners([s.id], "cpu")} />
                  </TableCell>
                  <TableCell>
                    <UsageCell series={usage.owners([s.id], "memory")} />
                  </TableCell>
                  <TableCell onClick={stopRowClick}>
                    <Confirm
                      title={`Remove ${name}?`}
                      description="It stops the instance, drops its resources and removes the worktrees it owns."
                      action="Remove"
                      run={async (force) => {
                        await removeSharedInstance(name, force)

                        return `${name} removed`
                      }}
                      trigger={
                        <Button variant="ghost" size="icon-sm" aria-label={`Remove ${name}`}>
                          <Trash2Icon />
                        </Button>
                      }
                    />
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}
