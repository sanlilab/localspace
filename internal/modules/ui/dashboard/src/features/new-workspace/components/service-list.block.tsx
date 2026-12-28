import { SearchXIcon } from "lucide-react"
import { useState, type ReactNode } from "react"

import type { FacetMenu } from "@/components/data-table/facet.types"
import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { Toolbar } from "@/components/data-table/toolbar"
import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"

interface ServiceListProps<T> {
  services: T[]
  nameOf: (service: T) => string
  /** facet narrows the list to the services with one of its options, which a menu offers when there are several. */
  facet: Pick<FacetMenu, "id" | "label" | "all" | "options"> & { value: (service: T) => string }
  /** children draw the table of the services of one page. */
  children: (services: T[]) => ReactNode
}

/**
 * ServiceList is the services of the form's step, which a search and a menu narrow, in pages. A choice made on one page
 * stays when another page shows: the form holds it.
 */
export function ServiceList<T>({ services, nameOf, facet, children }: ServiceListProps<T>) {
  const [query, setQuery] = useState("")
  const [chosen, setChosen] = useState<string[]>([])

  const found = services.filter(
    (s) =>
      nameOf(s).toLowerCase().includes(query.toLowerCase()) && (chosen.length === 0 || chosen.includes(facet.value(s)))
  )
  const paged = usePaged(found)
  const clear = () => {
    setQuery("")
    setChosen([])
  }

  return (
    <>
      {/* The toolbar keeps a card's padding at its sides, which this table, inside the card's own, does not need. */}
      <div className="-mx-(--card-spacing)">
        <Toolbar
          placeholder="Search services"
          query={query}
          onQuery={setQuery}
          facets={facet.options.length > 1 ? [{ ...facet, chosen, onChange: setChosen }] : []}
          filtered={query !== "" || chosen.length > 0}
          onClear={clear}
        />
      </div>
      {found.length === 0 ? (
        <EmptyState icon={SearchXIcon} title="No services match">
          <Button type="button" variant="outline" size="sm" className="mt-3" onClick={clear}>
            Clear filters
          </Button>
        </EmptyState>
      ) : (
        children(paged.rows)
      )}
      <Pager {...paged.pager} noun="services" className="px-2" />
    </>
  )
}
