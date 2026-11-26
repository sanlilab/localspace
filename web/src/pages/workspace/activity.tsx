import type * as c from "@/api/contract"
import { useLive } from "@/api/live"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"

/** ActivityTab lists the workspace's events the page has seen, newest first, as `lo` records them. */
export function ActivityTab({ workspace }: { workspace: c.Workspace }) {
  const { events } = useLive()
  const own = events.filter((e) => e.owner === workspace.id).reverse()

  if (own.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>Nothing happened yet</EmptyTitle>
          <EmptyDescription>
            Starts, stops and failures show here as they happen, from the CLI
            too.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>When</TableHead>
          <TableHead>Event</TableHead>
          <TableHead>Unit</TableHead>
          <TableHead>Message</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {own.map((e) => (
          <TableRow key={e.seq}>
            <TableCell className="text-muted-foreground tabular-nums">
              {new Date(e.at).toLocaleTimeString()}
            </TableCell>
            <TableCell>{e.type}</TableCell>
            <TableCell>{e.unit}</TableCell>
            <TableCell className="whitespace-normal">{e.message}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
