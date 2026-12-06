import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type Header,
  type Row,
  type SortingState,
  type Updater,
} from "@tanstack/react-table"
import { ArrowDownIcon, ArrowUpIcon, ChevronsUpDownIcon, SearchXIcon } from "lucide-react"
import { Fragment, useRef, useState, type ReactNode } from "react"

import { Pager } from "@/components/data-table/pager.block"
import { defaultPageSize, pagingOf } from "@/components/data-table/paging.util"
import { Toolbar, type FacetMenu } from "@/components/data-table/toolbar"
import { useTableSearch } from "@/components/data-table/search"
import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Table, TableBody, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { compareNames, compareStatus, statusesBySeverity } from "@/utils/compare"

/**
 * SortBy is how a column sorts, and what a row gives to sort by. A name sorts in natural order, a status by severity,
 * the worst first, a number the highest first (times are numbers). A row without a value, a number nobody measured,
 * comes last in both directions.
 */
export type SortBy<T> =
  | { by: "name"; value: (row: T) => string | undefined }
  | { by: "status"; value: (row: T) => string }
  | { by: "number"; value: (row: T) => number | undefined }

/** ColumnSpec is a column of the head: without sort it is a plain header. */
export interface ColumnSpec<T> {
  id: string
  header: string
  sort?: SortBy<T>
}

/** FacetSpec lets a table be narrowed to the rows that have one value of something, chosen from a menu. */
export interface FacetSpec<T> {
  id: string
  /** label names the menu, and the filter in the message of an empty result. */
  label: string
  /** all is the menu's entry for no choice, such as "All statuses". */
  all: string
  value: (row: T) => string | undefined
  /** status lists the choices from the worst status to the best, instead of by name. */
  status?: boolean
}

/** SearchSpec makes a table searchable: text is what a row is found by, which the search matches in part. */
export interface SearchSpec<T> {
  placeholder: string
  text: (row: T) => string
}

interface DataTableProps<T> {
  data: T[]
  /** columns, search and facets are the same on every render: define them once, beside the component. */
  columns: ColumnSpec<T>[]
  search?: SearchSpec<T>
  facets?: FacetSpec<T>[]
  rowId: (row: T) => string
  /** defaultSort is the order the URL does not name. */
  defaultSort: { id: string; desc: boolean }
  /** renderRow gives the row's TableRow; its cells follow the columns, then the cell of its actions. */
  renderRow: (row: T) => ReactNode
  /** actions says each row ends with a cell of buttons, under a header without a name. */
  actions?: boolean
  /** noun is what the rows are, plural, for the message of an empty result. */
  noun: string
  /** prefix names this table's params in the URL when the page shows another table too. */
  prefix?: string
}

const noFacets: never[] = []

/**
 * DataTable is the table of the dashboard: its headers sort, a search field and facet menus narrow it, a pager under
 * it moves between its pages, and the sort, the filters and the page live in the URL, so a reload or a link keeps them. The sorting is TanStack Table's; the filtering
 * runs here, over the rows the page already has. Live updates re-sort the rows, except while one is hovered, focused
 * with the keyboard or has its menu open: the rows hold their order until the pointer leaves.
 */
export function DataTable<T>({
  data,
  columns,
  search,
  facets = noFacets,
  rowId,
  defaultSort,
  renderRow,
  actions = false,
  noun,
  prefix,
}: DataTableProps<T>) {
  const url = useTableSearch(prefix)
  const query = url.get("q") ?? ""
  const chosen = facets.map((f) => url.get(f.id))
  const filtered = query !== "" || chosen.some((v) => v !== undefined)

  const rows = data.filter(
    (row) =>
      (search === undefined || search.text(row).toLowerCase().includes(query.toLowerCase())) &&
      facets.every((f, i) => chosen[i] === undefined || f.value(row) === chosen[i])
  )

  const paging = pagingOf(rows.length, url.number("page"), url.number("per"))
  const sorting = sortingOf(url.get("sort"), url.get("dir"), columns, defaultSort)
  const defs = columns.map((c) => columnDef(c))
  // The table's functions are not memoized, which is right: they are only called while rendering, below.
  // oxlint-disable-next-line react/incompatible-library
  const table = useReactTable({
    data: rows,
    columns: defs,
    getRowId: rowId,
    state: { sorting },
    onSortingChange: (updater: Updater<SortingState>) => {
      const next = (typeof updater === "function" ? updater(sorting) : updater)[0] ?? defaultSort
      const isDefault = next.id === defaultSort.id && next.desc === defaultSort.desc
      url.set({
        sort: isDefault ? undefined : next.id,
        dir: isDefault ? undefined : next.desc ? "desc" : "asc",
        page: undefined,
      })
    },
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    // The rows are new on every render, and each pass over new rows would otherwise reset a page that does not exist.
    autoResetPageIndex: false,
    enableSortingRemoval: false,
    enableMultiSort: false,
  })

  const menus: FacetMenu[] = facets.map((f, i) => ({
    id: f.id,
    label: f.label,
    all: f.all,
    options: options(f, data, chosen[i]),
    value: chosen[i],
    onChange: (value) => {
      url.set({ [f.id]: value, page: undefined })
    },
  }))
  const clear = () => {
    url.set({ q: undefined, page: undefined, ...Object.fromEntries(facets.map((f) => [f.id, undefined])) })
  }
  const key = `${sorting[0]?.id ?? ""}:${String(sorting[0]?.desc)}:${query}:${chosen.join(",")}`

  return (
    <div className="flex flex-col gap-3">
      {(search !== undefined || facets.length > 0) && (
        <Toolbar
          placeholder={search?.placeholder}
          query={query}
          onQuery={(q) => {
            url.set({ q: q === "" ? undefined : q, page: undefined })
          }}
          facets={menus}
          filtered={filtered}
          onClear={clear}
        />
      )}
      {rows.length === 0 && filtered ? (
        <EmptyState icon={SearchXIcon} title={`No ${noun} match`}>
          <span className="block">Nothing matches {describe(query, facets, chosen)}.</span>
          <Button variant="outline" size="sm" className="mt-3" onClick={clear}>
            Clear filters
          </Button>
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              {table.getFlatHeaders().map((h) => (
                <SortHead key={h.id} header={h} />
              ))}
              {actions && <TableHead className="w-0" />}
            </TableRow>
          </TableHeader>
          <Body rows={table.getRowModel().rows} orderKey={key} start={paging.start} end={paging.end}>
            {renderRow}
          </Body>
        </Table>
      )}
      <Pager
        paging={paging}
        noun={noun}
        onPage={(page) => {
          url.set({ page: page === 1 ? undefined : page })
        }}
        onSize={(size) => {
          url.set({ per: size === defaultPageSize ? undefined : size, page: undefined })
        }}
      />
    </div>
  )
}

/** describe names the filters that hide the rows: the search, then each facet that has a choice. */
function describe<T>(query: string, facets: FacetSpec<T>[], chosen: (string | undefined)[]) {
  const parts = facets.flatMap((f, i) => (chosen[i] === undefined ? [] : [`${f.label.toLowerCase()} “${chosen[i]}”`]))

  return [...(query === "" ? [] : [`“${query}”`]), ...parts].join(" with ")
}

/** options are the values a facet has in the rows, and the one chosen when no row has it any more. */
function options<T>(facet: FacetSpec<T>, data: T[], chosen: string | undefined) {
  const values = data.flatMap((row) => facet.value(row) ?? [])
  const all = chosen === undefined ? values : [...values, chosen]

  return facet.status === true ? statusesBySeverity(all) : [...new Set(all)].toSorted(compareNames)
}

/** sortingOf is the sort the URL names, when it names a column that sorts, else the default. */
function sortingOf<T>(
  sort: string | undefined,
  dir: string | undefined,
  columns: ColumnSpec<T>[],
  fallback: { id: string; desc: boolean }
): SortingState {
  const named = columns.find((c) => c.id === sort && c.sort !== undefined)

  return [named === undefined ? fallback : { id: named.id, desc: dir === "desc" }]
}

function byName<T>(a: Row<T>, b: Row<T>, column: string) {
  return compareNames(a.getValue<string>(column), b.getValue<string>(column))
}

function byStatus<T>(a: Row<T>, b: Row<T>, column: string) {
  return compareStatus(a.getValue<string>(column), b.getValue<string>(column))
}

function noValue() {
  return null
}

/** columnDef gives TanStack Table a column: what its rows give, and how that sorts. */
function columnDef<T>({ id, header, sort }: ColumnSpec<T>): ColumnDef<T> {
  return {
    id,
    header,
    accessorFn: sort?.value ?? noValue,
    enableSorting: sort !== undefined,
    sortingFn: sort?.by === "name" ? byName : sort?.by === "status" ? byStatus : "basic",
    // The worst status and the first name come first; of numbers, the most and the latest.
    sortDescFirst: sort?.by === "number",
    sortUndefined: "last",
  }
}

const ariaSort = { asc: "ascending", desc: "descending" } as const

/** SortHead is a column header: a button that sorts by the column, and again to reverse it, with its direction. */
function SortHead<T>({ header }: { header: Header<T, unknown> }) {
  const column = header.column
  const label = flexRender(column.columnDef.header, header.getContext())
  const sorted = column.getIsSorted()

  if (!column.getCanSort()) {
    return <TableHead>{label}</TableHead>
  }

  const Arrow = sorted === "desc" ? ArrowDownIcon : sorted === "asc" ? ArrowUpIcon : ChevronsUpDownIcon

  return (
    <TableHead aria-sort={sorted === false ? "none" : ariaSort[sorted]}>
      <button
        type="button"
        className="group/sort -mx-1 inline-flex items-center gap-1 rounded-md px-1 py-0.5 outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
        onClick={column.getToggleSortingHandler()}
      >
        {label}
        <Arrow
          aria-hidden
          className={
            sorted === false
              ? "size-3 text-muted-foreground opacity-0 group-hover/sort:opacity-100 group-focus-visible/sort:opacity-100"
              : "size-3.5"
          }
        />
      </button>
    </TableHead>
  )
}

interface BodyProps<T> {
  rows: Row<T>[]
  /** orderKey names the sort and filters: when it changes the rows are free to move, whatever is hovered. */
  orderKey: string
  /** start and end are the rows of the page, counted in the order shown. */
  start: number
  end: number
  children: (row: T) => ReactNode
}

/**
 * Body shows the rows in the order the table sorted them, except that, while the pointer is over them, a key has
 * focus or a menu in a row is open, they keep the order they had when that began; the new order shows once it ends.
 */
function Body<T>({ rows, orderKey, start, end, children }: BodyProps<T>) {
  const body = useRef<HTMLTableSectionElement>(null)
  const hovered = useRef(false)
  const [held, setHeld] = useState<{ key: string; ids: string[] } | null>(null)

  const shown = held?.key === orderKey ? heldOrder(rows, held.ids) : rows

  const sync = () => {
    const el = body.current
    const pinned =
      hovered.current || (el !== null && el.querySelector(":focus-visible, [aria-expanded='true']") !== null)
    setHeld((h) => {
      if (!pinned) {
        return null
      }

      return h?.key === orderKey ? h : { key: orderKey, ids: shown.map((r) => r.id) }
    })
  }

  return (
    <TableBody
      ref={body}
      onPointerEnter={() => {
        hovered.current = true
        sync()
      }}
      onPointerMove={() => {
        if (held?.key !== orderKey) {
          hovered.current = true
          sync()
        }
      }}
      onPointerLeave={() => {
        hovered.current = false
        sync()
      }}
      onFocus={sync}
      onBlur={() => {
        // The focus has not landed yet: ask once it has.
        setTimeout(sync, 0)
      }}
    >
      {shown.slice(start, end).map((row) => (
        <Fragment key={row.id}>{children(row.original)}</Fragment>
      ))}
    </TableBody>
  )
}

/** heldOrder puts the rows in the order they were held in: those that left drop out, new ones go last. */
function heldOrder<T>(rows: Row<T>[], ids: string[]) {
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kept = ids.flatMap((id) => byId.get(id) ?? [])
  const known = new Set(ids)

  return [...kept, ...rows.filter((r) => !known.has(r.id))]
}
