import { Trash2Icon } from "lucide-react"

import { Confirm } from "@/components/confirm-dialog"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { PublicURL } from "@/features/workspaces/components/public-url"
import { UsageCell } from "@/features/workspaces/components/usage-cell"
import { removeSharedInstance } from "@/features/workspaces/api/workspaces"
import { useUsage } from "@/lib/usage"
import type * as c from "@/types/api"

/** SharedCard lists the shared instances: what each uses, its status, who uses it, and Remove. */
export function SharedCard({ instances }: { instances: c.SharedInstance[] }) {
  const usage = useUsage()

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
              <TableHead>CPU</TableHead>
              <TableHead>Memory</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Used by</TableHead>
              <TableHead>URL</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {instances.map((s) => {
              const name = `${s.service}@${s.ref}`

              return (
                <TableRow key={s.id}>
                  <TableCell className="font-medium">{name}</TableCell>
                  <TableCell>
                    <UsageCell series={usage.owners([s.id], "cpu")} />
                  </TableCell>
                  <TableCell>
                    <UsageCell series={usage.owners([s.id], "memory")} />
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={s.status} />
                  </TableCell>
                  <TableCell>{s.users.join(", ") || "nobody"}</TableCell>
                  <TableCell>{s.publicUrl ? <PublicURL url={s.publicUrl} next={s.nextUrl} /> : null}</TableCell>
                  <TableCell>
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
