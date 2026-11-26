import "@xterm/xterm/css/xterm.css"

import { FitAddon } from "@xterm/addon-fit"
import { SearchAddon, type ISearchOptions } from "@xterm/addon-search"
import { WebLinksAddon } from "@xterm/addon-web-links"
import { Terminal, type ITerminalOptions } from "@xterm/xterm"
import { useEffect, useRef, useState } from "react"
import stripAnsi from "strip-ansi"

/** Level is how serious a log line reads. */
export type Level = "error" | "warn" | "info"

/** Filter is which lines a log shows: all, or only those of one level. */
export type Filter = "all" | "error" | "warn"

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

/** levelOf reads a line's level from the words in it, colors aside; most lines are info. */
export function levelOf(text: string): Level {
  const plain = stripAnsi(text)
  if (errorWords.test(plain)) {
    return "error"
  }

  return warnWords.test(plain) ? "warn" : "info"
}

/** The terminal's background: a dark terminal in both themes, as the logs were written for one. */
export const terminalBackground = "#09090b"

/** terminalOptions are what every terminal of the dashboard shares, logs and shells. */
export const terminalOptions = {
  theme: {
    background: terminalBackground,
    foreground: "#e4e4e7",
    cursor: "#e4e4e7",
    selectionBackground: "#3f3f46",
  },
  fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace",
  fontSize: 12,
  lineHeight: 1.3,
  scrollback: 10_000,
  // Search decorations are a proposed API.
  allowProposedApi: true,
}

const searchOptions: ISearchOptions = {
  incremental: true,
  decorations: {
    matchBackground: "#854d0e",
    activeMatchBackground: "#ea580c",
    matchOverviewRuler: "#facc15",
    activeMatchColorOverviewRuler: "#ea580c",
  },
}

// Unit prefixes take the ANSI colors docker compose uses, picked by name so a unit keeps its color.
const unitColors = [36, 33, 32, 35, 34, 96, 93, 92, 95, 94]

function unitPrefix(unit: string) {
  let h = 0
  for (const ch of unit) {
    h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0
  }

  return `\u001B[${String(unitColors[h % unitColors.length])}m${unit} |\u001B[0m `
}

/** OpenTerminal is a terminal in the page with its search; dispose takes it down. */
export interface OpenTerminal {
  terminal: Terminal
  search: SearchAddon
  dispose: () => void
}

/** openTerminal puts a terminal in el that fits it as it resizes; dispose takes it down again. */
export function openTerminal(el: HTMLElement, options: ITerminalOptions): OpenTerminal {
  const terminal = new Terminal({ ...terminalOptions, ...options })
  const fit = new FitAddon()
  const search = new SearchAddon()
  terminal.loadAddon(fit)
  terminal.loadAddon(search)
  terminal.loadAddon(new WebLinksAddon())
  terminal.open(el)
  fit.fit()

  const resize = new ResizeObserver(() => {
    fit.fit()
  })
  resize.observe(el)

  return {
    terminal,
    search,
    dispose: () => {
      resize.disconnect()
      terminal.dispose()
    },
  }
}

/** Found is where the search is: the active match and how many there are. */
export interface Found {
  index: number
  count: number
}

/**
 * useLogTerminal keeps a read-only terminal showing lines through filter: it writes only the lines it lacks, and every
 * line again when the filter changes. box goes on the element the terminal fills.
 */
export function useLogTerminal(lines: Line[], filter: Filter, showUnit: boolean) {
  const box = useRef<HTMLDivElement>(null)
  const term = useRef<OpenTerminal | null>(null)
  // What the terminal shows: the filter and prefixes it was written with, and the last line written.
  const written = useRef<{ filter: Filter; showUnit: boolean; last: number } | null>(null)
  const [found, setFound] = useState<Found | null>(null)

  useEffect(() => {
    const t =
      box.current === null
        ? null
        : openTerminal(box.current, { disableStdin: true, convertEol: true, cursorInactiveStyle: "none" })
    const results = t?.search.onDidChangeResults((r) => {
      setFound({ index: r.resultIndex, count: r.resultCount })
    })
    term.current = t
    written.current = null

    return () => {
      results?.dispose()
      t?.dispose()
      term.current = null
    }
  }, [])

  useEffect(() => {
    const t = term.current
    if (!t) {
      return
    }

    let last = written.current?.last ?? -1
    if (written.current?.filter !== filter || written.current.showUnit !== showUnit) {
      t.terminal.reset()
      last = -1
    }

    const out = lines
      .filter((l) => l.id > last && (filter === "all" || l.level === filter))
      .map((l) => (showUnit ? unitPrefix(l.unit) : "") + l.text)
    if (out.length > 0) {
      t.terminal.write(out.join("\n") + "\n")
    }

    written.current = { filter, showUnit, last: lines.at(-1)?.id ?? last }
  }, [lines, filter, showUnit])

  /** find steps to the next match of query, or the previous one; an empty query clears the marks. */
  const find = (query: string, next: boolean) => {
    const search = term.current?.search
    if (query === "") {
      search?.clearDecorations()
      setFound(null)
    } else if (next) {
      search?.findNext(query, searchOptions)
    } else {
      search?.findPrevious(query, searchOptions)
    }
  }

  return { box, found, find }
}
