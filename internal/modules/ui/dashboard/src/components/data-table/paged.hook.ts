import { useState } from "react"

import { pagingOf } from "@/components/data-table/paging.util"

/**
 * usePaged pages a list that keeps no state in the URL, such as a table in a dialog: the rows of the page it is on,
 * and what a Pager needs to move. size is the page it starts with.
 */
export function usePaged<T>(rows: T[], size?: number) {
  const [state, setState] = useState<{ page: number; size: number | undefined }>({ page: 1, size })
  const paging = pagingOf(rows.length, state.page, state.size)

  return {
    rows: rows.slice(paging.start, paging.end),
    /** pager is what the Pager under the table takes. */
    pager: {
      paging,
      onPage: (page: number) => {
        setState((s) => ({ ...s, page }))
      },
      onSize: (next: number) => {
        setState({ page: 1, size: next })
      },
    },
  }
}
