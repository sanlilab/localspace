import { SearchIcon, XIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { Button } from "@/components/ui/button"
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"

/** all stands for no choice in a facet's menu, which cannot hold an empty value. */
const all = "all"

export interface FacetMenu {
  id: string
  /** label names the menu to a screen reader. */
  label: string
  /** all is the menu's entry that lets every row through, such as "All statuses". */
  all: string
  options: string[]
  value: string | undefined
  onChange: (value: string | undefined) => void
}

interface ToolbarProps {
  placeholder?: string
  query: string
  onQuery: (query: string) => void
  facets: FacetMenu[]
  filtered: boolean
  onClear: () => void
}

/** Toolbar is what sits above a table: a search field, a menu for each facet, and Clear while a filter is on. */
export function Toolbar({ placeholder, query, onQuery, facets, filtered, onClear }: ToolbarProps) {
  return (
    <div className="flex flex-wrap items-center gap-2 px-(--card-spacing)">
      {placeholder !== undefined && <SearchField placeholder={placeholder} value={query} onChange={onQuery} />}
      {facets.map((f) => (
        <Select
          key={f.id}
          value={f.value ?? all}
          onValueChange={(v) => {
            f.onChange(v === all ? undefined : v)
          }}
        >
          <SelectTrigger size="sm" aria-label={f.label}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={all}>{f.all}</SelectItem>
            {f.options.map((o) => (
              <SelectItem key={o} value={o}>
                {o}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ))}
      {filtered && (
        <Button variant="ghost" size="sm" onClick={onClear}>
          <XIcon data-icon="inline-start" />
          Clear
        </Button>
      )}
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
