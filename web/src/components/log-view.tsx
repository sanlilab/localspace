import { SearchIcon } from "lucide-react"
import { useRef, useState, type ReactNode } from "react"

import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { cn } from "@/lib/utils"

/** Level is how serious a log line reads. */
export type Level = "error" | "warn" | "info"

/** A line of a log, with an ID that stays its own while older lines drop off. */
export interface Line {
  id: number
  unit: string
  text: string
  level: Level
}

// Words that mark a line, in plain text or structured logs ("level":"error", level=warn, [ERROR], E1126, panic:).
const errorWords = /\b(?:error|err|fatal|panic|exception|critical|crit|emerg|alert)\b|^E\d{4}\b/iu
const warnWords = /\b(?:warn|warning|deprecated)\b|^W\d{4}\b/iu

/** levelOf reads a line's level from the words in it; most lines are info. */
export function levelOf(text: string): Level {
  if (errorWords.test(text)) {
    return "error"
  }

  return warnWords.test(text) ? "warn" : "info"
}

type Filter = "all" | "error" | "warn"

const levelTone: Record<Level, string> = {
  error: "text-red-600 dark:text-red-400",
  warn: "text-amber-600 dark:text-amber-400",
  info: "",
}

/** highlight marks every case-insensitive match of query in text. */
function highlight(text: string, query: string): ReactNode {
  if (query === "") {
    return text
  }

  const parts: ReactNode[] = []
  const lower = text.toLowerCase()
  const needle = query.toLowerCase()
  let from = 0

  for (let at = lower.indexOf(needle); at !== -1; at = lower.indexOf(needle, from)) {
    parts.push(
      text.slice(from, at),
      <mark key={at} className="rounded-sm bg-yellow-200 text-foreground dark:bg-yellow-500/40">
        {text.slice(at, at + query.length)}
      </mark>
    )
    from = at + query.length
  }

  parts.push(text.slice(from))

  return parts
}

interface LogViewProps {
  lines: Line[]
  /** showUnit prefixes each line with its unit, for logs of several units. */
  showUnit: boolean
  empty?: string
  /** extra goes at the start of the toolbar, such as a unit picker. */
  extra?: ReactNode
}

/** LogView shows log lines with a level filter (all, errors, warnings) and a search that highlights its matches. */
export function LogView({ lines, showUnit, empty = "No lines yet.", extra }: LogViewProps) {
  const [filter, setFilter] = useState<Filter>("all")
  const [query, setQuery] = useState("")
  // Stuck follows the newest line until the reader scrolls up, and again once they scroll back down.
  const stuck = useRef(true)
  const follow = (el: HTMLDivElement | null) => {
    const box = el?.parentElement
    if (box && stuck.current) {
      box.scrollTop = box.scrollHeight
    }
  }

  const counts = { error: 0, warn: 0 }
  for (const l of lines) {
    if (l.level !== "info") {
      counts[l.level]++
    }
  }

  const needle = query.toLowerCase()
  const visible = lines.filter(
    (l) =>
      (filter === "all" || l.level === filter) &&
      (needle === "" || l.text.toLowerCase().includes(needle) || (showUnit && l.unit.includes(needle)))
  )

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
        <InputGroup className="ml-auto w-72">
          <InputGroupAddon>
            <SearchIcon />
          </InputGroupAddon>
          <InputGroupInput
            placeholder="Search the log"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
            }}
          />
        </InputGroup>
      </div>
      <div
        className="h-[32rem] overflow-auto rounded-lg border bg-muted/30 p-3 font-mono text-xs leading-relaxed"
        onScroll={(e) => {
          const box = e.currentTarget
          stuck.current = box.scrollHeight - box.scrollTop - box.clientHeight < 40
        }}
      >
        {visible.length === 0 && (
          <p className="text-muted-foreground">{lines.length === 0 ? empty : "No line matches."}</p>
        )}
        {visible.map((l, i) => (
          <div
            key={l.id}
            ref={i === visible.length - 1 ? follow : undefined}
            className={cn("break-all whitespace-pre-wrap", levelTone[l.level])}
          >
            {showUnit && <span className="text-muted-foreground">{l.unit} | </span>}
            {highlight(l.text, query)}
          </div>
        ))}
      </div>
    </div>
  )
}
