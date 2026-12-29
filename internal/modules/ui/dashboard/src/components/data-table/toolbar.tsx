import { SearchIcon, XIcon } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"

import { FacetChecks } from "@/components/data-table/facet-checks.block"
import { FacetSelect } from "@/components/data-table/facet-select.block"
import type { FacetMenu } from "@/components/data-table/facet.types"
import { Button } from "@/components/ui/button"
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"

interface ToolbarProps {
  placeholder?: string
  query: string
  onQuery: (query: string) => void
  facets: FacetMenu[]
  filtered: boolean
  onClear: () => void
  /** children are the buttons at the end of the toolbar. */
  children?: ReactNode
}

/** Toolbar is what sits above a table: a search field, a menu for each facet, and Clear while a filter is on. */
export function Toolbar({ placeholder, query, onQuery, facets, filtered, onClear, children }: ToolbarProps) {
  return (
    <div className="flex flex-wrap items-center gap-2 px-(--card-spacing)">
      {placeholder !== undefined && <SearchField placeholder={placeholder} value={query} onChange={onQuery} />}
      {facets.map((f) =>
        f.several === true ? <FacetChecks key={f.id} menu={f} /> : <FacetSelect key={f.id} menu={f} />
      )}
      {filtered && (
        <Button variant="ghost" size="sm" onClick={onClear}>
          <XIcon data-icon="inline-start" />
          Clear
        </Button>
      )}
      {children}
    </div>
  )
}

interface SearchFieldProps {
  placeholder: string
  value: string
  onChange: (value: string) => void
}

/**
 * SearchField keeps what is typed while the URL catches up with it, and takes the URL's text back only when
 * something else changed it, such as Clear or the back button.
 */
function SearchField({ placeholder, value, onChange }: SearchFieldProps) {
  const [text, setText] = useState(value)
  const sent = useRef(value)

  useEffect(() => {
    if (value !== sent.current) {
      sent.current = value
      setText(value)
    }
  }, [value])

  return (
    <InputGroup className="max-w-64">
      <InputGroupAddon>
        <SearchIcon />
      </InputGroupAddon>
      <InputGroupInput
        type="search"
        aria-label={placeholder}
        placeholder={placeholder}
        value={text}
        onChange={(e) => {
          sent.current = e.target.value
          setText(e.target.value)
          onChange(e.target.value)
        }}
      />
    </InputGroup>
  )
}
