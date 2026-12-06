import { ChevronLeftIcon, ChevronRightIcon, ChevronsLeftIcon, ChevronsRightIcon } from "lucide-react"
import { cn } from "cn"

import { pageSizes, type Paging } from "@/components/data-table/paging.util"
import { Button } from "@/components/ui/button"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"

interface PagerProps {
  paging: Paging
  /** noun is what the rows are, plural, as in "1–25 of 35 services". */
  noun: string
  onPage: (page: number) => void
  onSize: (size: number) => void
  /**
   * className replaces the padding at the sides, which is a card's. A table that does not run to a card's edges keeps
   * its cells' padding, px-2, and its pager says so.
   */
  className?: string
}

/**
 * Pager sits under a table: which rows of how many it shows, how many rows a page holds, and the buttons to move
 * between the pages. A list that fits the smallest page shows no pager.
 */
export function Pager({ paging: p, noun, onPage, onSize, className }: PagerProps) {
  if (p.total <= pageSizes[0]) {
    return null
  }

  const first = p.page === 1
  const last = p.page === p.pageCount

  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t px-(--card-spacing) pt-3 text-sm",
        className
      )}
    >
      <span className="text-muted-foreground tabular-nums">
        {p.start + 1}–{p.end} of {p.total} {noun}
      </span>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="flex items-center gap-2">
          <span className="text-muted-foreground">Rows per page</span>
          <Select
            value={String(p.size)}
            onValueChange={(v) => {
              onSize(Number(v))
            }}
          >
            <SelectTrigger size="sm" aria-label="Rows per page">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {pageSizes.map((s) => (
                <SelectItem key={s} value={String(s)}>
                  {s}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <span className="tabular-nums">
          Page {p.page} of {p.pageCount}
        </span>
        <div className="flex items-center gap-1">
          <PageButton label="First page" disabled={first} page={1} onPage={onPage}>
            <ChevronsLeftIcon />
          </PageButton>
          <PageButton label="Previous page" disabled={first} page={p.page - 1} onPage={onPage}>
            <ChevronLeftIcon />
          </PageButton>
          <PageButton label="Next page" disabled={last} page={p.page + 1} onPage={onPage}>
            <ChevronRightIcon />
          </PageButton>
          <PageButton label="Last page" disabled={last} page={p.pageCount} onPage={onPage}>
            <ChevronsRightIcon />
          </PageButton>
        </div>
      </div>
    </div>
  )
}

interface PageButtonProps {
  label: string
  disabled: boolean
  page: number
  onPage: (page: number) => void
  children: React.ReactNode
}

function PageButton({ label, disabled, page, onPage, children }: PageButtonProps) {
  return (
    <Button
      type="button"
      variant="outline"
      size="icon-sm"
      aria-label={label}
      disabled={disabled}
      onClick={() => {
        onPage(page)
      }}
    >
      {children}
    </Button>
  )
}
