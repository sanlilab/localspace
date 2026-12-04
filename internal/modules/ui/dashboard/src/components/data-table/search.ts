import { useNavigate, useSearch } from "@tanstack/react-router"
import { z } from "zod"

/**
 * tableSearch are the search params a table keeps in the URL: the column it sorts by, the direction, and the text it
 * searches. A route that shows a table spreads them into its validateSearch, with the params of the table's facets.
 */
export const tableSearch = {
  sort: z.string().optional(),
  dir: z.string().optional(),
  q: z.string().optional(),
}

/** sharedSearch are the params of a second table on the same page, which keeps its own, named after it. */
export const sharedSearch = {
  sharedSort: z.string().optional(),
  sharedDir: z.string().optional(),
  sharedQ: z.string().optional(),
}

/** paramName is the param a table keeps a field in: the field itself, or with the table's prefix as sharedSort. */
function paramName(prefix: string, field: string) {
  return prefix === "" ? field : `${prefix}${field.slice(0, 1).toUpperCase()}${field.slice(1)}`
}

/** TableSearch reads a table's fields from the URL's search params and changes them, in place, so back is not spent. */
export interface TableSearch {
  get: (field: string) => string | undefined
  set: (changes: Record<string, string | undefined>) => void
}

/** useTableSearch is the URL state of one table; the route must list its fields in its validateSearch. */
export function useTableSearch(prefix = ""): TableSearch {
  const search: Record<string, unknown> = useSearch({ strict: false })
  const navigate = useNavigate()

  return {
    get: (field) => {
      const value = search[paramName(prefix, field)]

      return typeof value === "string" && value !== "" ? value : undefined
    },
    set: (changes) => {
      const named = Object.fromEntries(Object.entries(changes).map(([field, v]) => [paramName(prefix, field), v]))
      void navigate({ to: ".", search: (previous) => ({ ...previous, ...named }), replace: true })
    },
  }
}
