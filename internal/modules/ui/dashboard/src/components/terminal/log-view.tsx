import { ChevronDownIcon, ChevronUpIcon, SearchIcon } from "lucide-react"
import { useState, type ReactNode } from "react"

import { useLogTerminal, type Filter, type Found, type Line } from "@/components/terminal/log-terminal"
import { FullscreenButton, TerminalSettingsButton } from "@/components/terminal/terminal-settings"
import { useFullscreen } from "@/hooks/use-fullscreen"
import { PortalContainer } from "@/lib/portal-container"
import { cn } from "@/lib/utils"
import { useTerminalAppearance } from "@/stores/terminal-settings"
import { Segmented } from "@/components/segmented"
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@/components/ui/input-group"

interface LogViewProps {
  lines: Line[]
  /** showUnit prefixes each line with its unit, for logs of several units. */
  showUnit: boolean
  empty?: string
  /** extra goes at the start of the toolbar, such as a unit picker. */
  extra?: ReactNode
  /** source names where the lines come from, such as a stream; lines of another source start the terminal over. */
  source?: string
}

/**
 * LogView shows log lines in a terminal (xterm.js), colors and all, with a level filter (all, errors, warnings) and a
 * search that marks its matches and steps through them. It goes on full screen, toolbar and all.
 */
export function LogView({ lines, showUnit, empty = "No lines yet.", extra, source }: LogViewProps) {
  const [filter, setFilter] = useState<Filter>("all")
  const appearance = useTerminalAppearance()
  const { box, found, find } = useLogTerminal(lines, filter, showUnit, appearance.options, source)
  const screen = useFullscreen<HTMLDivElement>()

  const counts = { error: 0, warn: 0 }
  for (const l of lines) {
    if (l.level !== "info") {
      counts[l.level]++
    }
  }

  return (
    <div ref={screen.ref} className={cn("flex flex-col gap-3", screen.full && "bg-background p-4")}>
      <PortalContainer value={screen.container}>
        <div className="flex flex-wrap items-center gap-3">
          {extra}
          <Segmented
            size="sm"
            value={filter}
            options={[
              { value: "all", label: `All ${lines.length}` },
              { value: "error", label: `Errors ${counts.error}`, className: "data-[state=on]:text-red-600" },
              { value: "warn", label: `Warnings ${counts.warn}`, className: "data-[state=on]:text-amber-600" },
            ]}
            onValueChange={setFilter}
          />
          <SearchBox found={found} find={find} />
          <TerminalSettingsButton />
          <FullscreenButton full={screen.full} onClick={screen.toggle} />
        </div>
      </PortalContainer>
      <div
        className={cn("relative overflow-hidden rounded-lg border p-2", screen.full ? "min-h-0 flex-1" : "h-[32rem]")}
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
