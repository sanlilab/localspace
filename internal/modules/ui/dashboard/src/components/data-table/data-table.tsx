import {
  constructSortFn,
  createSortedRowModel,
  FlexRender,
  rowSortingFeature,
  sortFn_basic,
  tableFeatures,
  useTable,
  type ColumnDef,
  type Header,
  type Row,
  type RowData,
  type SortingState,
  type Updater,
} from "@tanstack/react-table"
import { ArrowDownIcon, ArrowUpIcon, ChevronsUpDownIcon, SearchXIcon } from "lucide-react"
import { Fragment, useMemo, useRef, useState, type ReactNode } from "react"

import type { FacetMenu } from "@/components/data-table/facet.types"
import { Pager } from "@/components/data-table/pager.block"
import { defaultPageSize, pagingOf } from "@/components/data-table/paging.util"
import { Toolbar } from "@/components/data-table/toolbar"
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
  /** className sizes the column, so that tables on one page line up. */
  className?: string
  sort?: SortBy<T>
}

/** FacetSpec lets a table be narrowed to the rows that have a value of something, chosen from a menu. */
export interface FacetSpec<T> {
  id: string
  /** label names the menu, and the filter in the message of an empty result. */
  label: string
  /** all is the menu's entry for no choice, such as "All statuses". */
  all: string
  /** value is what a row has of it; a row with several shows for each. */
  value: (row: T) => string | string[] | undefined
  /** status lists the choices from the worst status to the best, instead of by name. */
  status?: boolean
  /** several lets the menu hold more than one choice; a row with any of them shows. */
  several?: boolean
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
  /** tools are buttons for the rows shown, at the end of the toolbar. */
  tools?: ReactNode
}

const noFacets: never[] = []

const features = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
})

/**
 * DataTable is the table of the dashboard: its headers sort, a search field and facet menus narrow it, a pager under
 * it moves between its pages, and the sort, the filters and the page live in the URL, so a reload or a link keeps them. The sorting is TanStack Table's; the filtering
 * runs here, over the rows the page already has. Live updates re-sort the rows, except while one is hovered, focused
 * with the keyboard or has its menu open: the rows hold their order until the pointer leaves.
 */
export function DataTable<T extends RowData>({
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
  tools,
}: DataTableProps<T>) {
  const url = useTableSearch(prefix)
  const query = url.get("q") ?? ""
  const chosen = facets.map((f) => url.list(f.id))
  const filtered = query !== "" || chosen.some((c) => c.length > 0)

  const rows = data.filter(
    (row) =>
      (search === undefined || search.text(row).toLowerCase().includes(query.toLowerCase())) &&
      facets.every((f, i) => chosen[i].length === 0 || valuesOf(f, row).some((v) => chosen[i].includes(v)))
  )

  const paging = pagingOf(rows.length, url.number("page"), url.number("per"))
  const sorting = sortingOf(url.get("sort"), url.get("dir"), columns, defaultSort)
  const defs = useMemo(() => columns.map((c) => columnDef(c)), [columns])
  const table = useTable({
    features,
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
    enableSortingRemoval: false,
    enableMultiSort: false,
  })

  const menus: FacetMenu[] = facets.map((f, i) => ({
    id: f.id,
    label: f.label,
    all: f.all,
    options: options(f, data, chosen[i]),
    several: f.several,
    chosen: chosen[i],
    onChange: (values) => {
      url.set({ [f.id]: values.length > 1 ? values : values[0], page: undefined })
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
        >
          {tools}
        </Toolbar>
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
                <SortHead key={h.id} header={h} className={columns.find((c) => c.id === h.id)?.className} />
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
function describe<T>(query: string, facets: FacetSpec<T>[], chosen: string[][]) {
  const parts = facets.flatMap((f, i) =>
    chosen[i].length === 0 ? [] : [`${f.label.toLowerCase()} ${chosen[i].map((v) => `“${v}”`).join(" or ")}`]
  )

  return [...(query === "" ? [] : [`“${query}”`]), ...parts].join(" with ")
}

/** valuesOf are the values a row has of a facet. */
function valuesOf<T>(facet: FacetSpec<T>, row: T) {
  return [facet.value(row) ?? []].flat()
}

/** options are the values a facet has in the rows, and those chosen when no row has them any more. */
function options<T>(facet: FacetSpec<T>, data: T[], chosen: string[]) {
  const all = [...data.flatMap((row) => valuesOf(facet, row)), ...chosen]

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

const byName = constructSortFn({ sort: compareNames })

const byStatus = constructSortFn({ sort: compareStatus })

function noValue() {
  return null
}

/** columnDef gives TanStack Table a column: what its rows give, and how that sorts. */
function columnDef<T extends RowData>({ id, header, sort }: ColumnSpec<T>): ColumnDef<typeof features, T> {
  return {
    id,
    header,
    accessorFn: sort?.value ?? noValue,
    enableSorting: sort !== undefined,
    sortFn: sort?.by === "name" ? byName : sort?.by === "status" ? byStatus : sortFn_basic,
    // The worst status and the first name come first; of numbers, the most and the latest.
    sortDescFirst: sort?.by === "number",
    sortUndefined: "last",
  }
}

const ariaSort = { asc: "ascending", desc: "descending" } as const

/** SortHead is a column header: a button that sorts by the column, and again to reverse it, with its direction. */
function SortHead<T extends RowData>({
  header,
  className,
}: {
  header: Header<typeof features, T>
  className: string | undefined
}) {
  const column = header.column
  const label = <FlexRender header={header} />
  const sorted = column.getIsSorted()

  if (!column.getCanSort()) {
    return <TableHead className={className}>{label}</TableHead>
  }

  const Arrow = sorted === "desc" ? ArrowDownIcon : sorted === "asc" ? ArrowUpIcon : ChevronsUpDownIcon

  return (
    <TableHead aria-sort={sorted === false ? "none" : ariaSort[sorted]} className={className}>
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

interface BodyProps<T extends RowData> {
  rows: Row<typeof features, T>[]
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
function Body<T extends RowData>({ rows, orderKey, start, end, children }: BodyProps<T>) {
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
function heldOrder<T extends RowData>(rows: Row<typeof features, T>[], ids: string[]) {
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kept = ids.flatMap((id) => byId.get(id) ?? [])
  const known = new Set(ids)

  return [...kept, ...rows.filter((r) => !known.has(r.id))]
}
