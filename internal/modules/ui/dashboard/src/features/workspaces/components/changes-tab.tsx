import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { RotateCwIcon } from "lucide-react"

import type * as c from "@/types/api"
import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useServiceActions } from "@/features/workspaces/api/services"
import { moving } from "@/utils/status"

/** masked is how a change shows a secret: the API sends this in place of its value. */
const masked = "********"

/** Side is a change's side as a cell shows it: a value, nothing when the service had none, a secret only as set. */
function Side({ value, secret }: { value: string; secret: boolean }) {
  if (value === "") {
    return <span className="text-muted-foreground">none</span>
  }

  return secret ? (
    <span className="text-muted-foreground">secret</span>
  ) : (
    <span className="font-mono text-xs">{value}</span>
  )
}

/**
 * ChangesTab lists what a running service started with that its template, its secrets or the sources of its external
 * parts now give other values, and restarts it to apply them.
 */
const noChanges: c.Change[] = []

export function ChangesTab({ workspace, service }: { workspace: string; service: c.ServiceState }) {
  const { restart } = useServiceActions(workspace, service.name)
  const changes = service.changes ?? noChanges
  const paged = usePaged(changes)

  if (changes.length === 0) {
    return (
      <EmptyState title="No changes">
        {service.name} runs with what its template gives it now, or it does not run.
      </EmptyState>
    )
  }

  return (
    <>
      <div className="flex items-center justify-between gap-4 px-(--card-spacing)">
        <p className="text-sm text-muted-foreground">
          {service.name} started with other values than its template gives it now. A restart applies them.
        </p>
        <Button
          variant="outline"
          disabled={restart.isPending || moving(service.status) || Boolean(service.shared)}
          onClick={() => {
            restart.mutate()
          }}
        >
          {restart.isPending ? (
            <Spinner data-icon="inline-start" />
          ) : (
            <RotateCwIcon data-icon="inline-start" className="text-amber-600" />
          )}
          Restart
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Field</TableHead>
            <TableHead>Started with</TableHead>
            <TableHead>Now</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((ch) => {
            const secret = ch.was === masked || ch.now === masked

            return (
              <TableRow key={ch.field}>
                <TableCell className="font-mono text-xs">{ch.field}</TableCell>
                <TableCell>
                  <Side value={ch.was} secret={secret} />
                </TableCell>
                <TableCell>
                  <Side value={ch.now} secret={secret} />
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="changes" />
    </>
  )
}
