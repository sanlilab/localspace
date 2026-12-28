import { useNavigate, useSearch } from "@tanstack/react-router"
import { z } from "zod"

/**
 * tableSearch are the search params a table keeps in the URL: the column it sorts by, the direction, the text it
 * searches, the page it is on and the rows of a page. A route that shows a table spreads them into its validateSearch, with the params of the table's facets.
 */
/** A page or a page size that is no whole number above zero is dropped, and the table shows its first page. */
const pageNumber = z
  .unknown()
  .optional()
  .transform((v) => (typeof v === "number" && Number.isInteger(v) && v > 0 ? v : undefined))

export const tableSearch = {
  sort: z.string().optional(),
  dir: z.string().optional(),
  q: z.string().optional(),
  page: pageNumber,
  per: pageNumber,
}

/** sharedSearch are the params of a second table on the same page, which keeps its own, named after it. */
export const sharedSearch = {
  sharedSort: z.string().optional(),
  sharedDir: z.string().optional(),
  sharedQ: z.string().optional(),
  sharedPage: pageNumber,
  sharedPer: pageNumber,
}

/** profileSearch are the params of the profiles table, which is under the one of the templates. */
export const profileSearch = {
  profileSort: z.string().optional(),
  profileDir: z.string().optional(),
  profileQ: z.string().optional(),
  profileTemplate: z.union([z.string(), z.array(z.string())]).optional(),
  profilePage: pageNumber,
  profilePer: pageNumber,
}

/** paramName is the param a table keeps a field in: the field itself, or with the table's prefix as sharedSort. */
function paramName(prefix: string, field: string) {
  return prefix === "" ? field : `${prefix}${field.slice(0, 1).toUpperCase()}${field.slice(1)}`
}

/** TableSearch reads a table's fields from the URL's search params and changes them, in place, so back is not spent. */
export interface TableSearch {
  get: (field: string) => string | undefined
  /** list is a field that can hold several values. */
  list: (field: string) => string[]
  number: (field: string) => number | undefined
  set: (changes: Record<string, string | string[] | number | undefined>) => void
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
    list: (field) => {
      const value = search[paramName(prefix, field)]

      return [value].flat().filter((v): v is string => typeof v === "string" && v !== "")
    },
    number: (field) => {
      const value = search[paramName(prefix, field)]

      return typeof value === "number" ? value : undefined
    },
    set: (changes) => {
      const named = Object.fromEntries(Object.entries(changes).map(([field, v]) => [paramName(prefix, field), v]))
      void navigate({ to: ".", search: (previous) => ({ ...previous, ...named }), replace: true })
    },
  }
}
