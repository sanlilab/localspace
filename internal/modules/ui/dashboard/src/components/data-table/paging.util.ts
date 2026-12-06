/** pageSizes are the rows a table can show on one page. */
export const pageSizes = [10, 25, 50, 100] as const

export const defaultPageSize = 25

/** Paging is one page of a list: which page it is, of how many, and the rows from start up to end. */
export interface Paging {
  page: number
  pageCount: number
  size: number
  total: number
  start: number
  end: number
}

/** pagingOf is the page of total rows that page names, or the nearest one that exists; the pages count from 1. */
export function pagingOf(total: number, page: number | undefined, size: number | undefined): Paging {
  const rows = size !== undefined && pageSizes.some((s) => s === size) ? size : defaultPageSize
  const pageCount = Math.max(1, Math.ceil(total / rows))
  const current = Math.min(Math.max(1, Math.trunc(page ?? 1)), pageCount)
  const start = (current - 1) * rows

  return { page: current, pageCount, size: rows, total, start, end: Math.min(start + rows, total) }
}
