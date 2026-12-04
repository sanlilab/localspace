import type * as c from "@/types/api"
import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { useLive } from "@/lib/live"
import { EmptyState } from "@/components/empty-state"
import { TableCell, TableRow } from "@/components/ui/table"

// Events are numbered in the order they happened, which sorts them finer than their times.
const columns: ColumnSpec<c.Event>[] = [
  { id: "when", header: "When", sort: { by: "number", value: (e) => e.seq } },
  { id: "event", header: "Event", sort: { by: "name", value: (e) => e.type } },
  { id: "unit", header: "Unit", sort: { by: "name", value: (e) => e.unit } },
  { id: "message", header: "Message" },
]

const facets: FacetSpec<c.Event>[] = [
  { id: "event", label: "Event", all: "All events", value: (e) => e.type },
  { id: "unit", label: "Unit", all: "All units", value: (e) => e.unit },
]

const search = {
  placeholder: "Search unit and message",
  text: (e: c.Event) => `${e.unit ?? ""} ${e.message}`,
}

/** ActivityTab lists the workspace's events the page has seen, newest first unless sorted otherwise, as `lo` records them. */
export function ActivityTab({ workspace }: { workspace: c.Workspace }) {
  const { events } = useLive()
  const own = events.filter((e) => e.owner === workspace.id)

  if (own.length === 0) {
    return (
      <EmptyState title="Nothing happened yet">
        Starts, stops and failures show here as they happen, from the CLI too.
      </EmptyState>
    )
  }

  return (
    <DataTable
      data={own}
      columns={columns}
      search={search}
      facets={facets}
      rowId={(e) => String(e.seq)}
      defaultSort={{ id: "when", desc: true }}
      noun="events"
      renderRow={(e) => (
        <TableRow>
          <TableCell className="text-muted-foreground tabular-nums">{new Date(e.at).toLocaleTimeString()}</TableCell>
          <TableCell>{e.type}</TableCell>
          <TableCell>{e.unit}</TableCell>
          <TableCell className="whitespace-normal">{e.message}</TableCell>
        </TableRow>
      )}
    />
  )
}
