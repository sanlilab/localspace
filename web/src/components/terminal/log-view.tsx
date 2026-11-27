import { ChevronDownIcon, ChevronUpIcon, SearchIcon } from "lucide-react"
import { useState, type ReactNode } from "react"

import { useLogTerminal, type Filter, type Found, type Line } from "@/components/terminal/log-terminal"
import { TerminalSettingsButton } from "@/components/terminal/terminal-settings"
import { useTerminalAppearance } from "@/stores/terminal-settings"
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@/components/ui/input-group"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

interface LogViewProps {
  lines: Line[]
  /** showUnit prefixes each line with its unit, for logs of several units. */
  showUnit: boolean
  empty?: string
  /** extra goes at the start of the toolbar, such as a unit picker. */
  extra?: ReactNode
}

/**
 * LogView shows log lines in a terminal (xterm.js), colors and all, with a level filter (all, errors, warnings) and a
 * search that marks its matches and steps through them.
 */
export function LogView({ lines, showUnit, empty = "No lines yet.", extra }: LogViewProps) {
  const [filter, setFilter] = useState<Filter>("all")
  const appearance = useTerminalAppearance()
  const { box, found, find } = useLogTerminal(lines, filter, showUnit, appearance.options)

  const counts = { error: 0, warn: 0 }
  for (const l of lines) {
    if (l.level !== "info") {
      counts[l.level]++
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        {extra}
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={filter}
          onValueChange={(v) => {
            // An empty value is the active item clicked again; the filter stays as it is.
            if (v === "all" || v === "error" || v === "warn") {
              setFilter(v)
            }
          }}
        >
          <ToggleGroupItem value="all">All {lines.length}</ToggleGroupItem>
          <ToggleGroupItem value="error" className="data-[state=on]:text-red-600">
            Errors {counts.error}
          </ToggleGroupItem>
          <ToggleGroupItem value="warn" className="data-[state=on]:text-amber-600">
            Warnings {counts.warn}
          </ToggleGroupItem>
        </ToggleGroup>
        <SearchBox found={found} find={find} />
        <TerminalSettingsButton />
      </div>
      <div
        className="relative h-[32rem] overflow-hidden rounded-lg border p-2"
        style={{ background: appearance.background }}
      >
        <div ref={box} className="size-full" />
        {lines.length === 0 && <p className="absolute top-3 left-3 font-mono text-xs text-zinc-400">{empty}</p>}
      </div>
    </div>
  )
}

/** SearchBox searches the terminal: Enter steps to the next match, Shift+Enter to the one before. */
function SearchBox({ found, find }: { found: Found | null; find: (query: string, next: boolean) => void }) {
  const [query, setQuery] = useState("")

  return (
    <InputGroup className="ml-auto w-80">
      <InputGroupAddon>
        <SearchIcon />
      </InputGroupAddon>
      <InputGroupInput
        placeholder="Search the log"
        value={query}
        onChange={(e) => {
          setQuery(e.target.value)
          find(e.target.value, true)
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            find(query, !e.shiftKey)
          }
        }}
      />
      <InputGroupAddon align="inline-end">
        {found !== null && query !== "" && (
          <span className="text-xs text-muted-foreground tabular-nums">
            {found.count === 0 ? "none" : `${String(found.index + 1)}/${String(found.count)}`}
          </span>
        )}
        <InputGroupButton
          size="icon-xs"
          aria-label="Previous match"
          onClick={() => {
            find(query, false)
          }}
        >
          <ChevronUpIcon />
        </InputGroupButton>
        <InputGroupButton
          size="icon-xs"
          aria-label="Next match"
          onClick={() => {
            find(query, true)
          }}
        >
          <ChevronDownIcon />
        </InputGroupButton>
      </InputGroupAddon>
    </InputGroup>
  )
}
