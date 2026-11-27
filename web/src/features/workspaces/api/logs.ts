import { useEffect, useState } from "react"

import { levelOf, type Line } from "@/components/terminal/log-terminal"
import { api } from "@/lib/api-client"
import { decode } from "@/lib/decode"
import type * as c from "@/types/api"

/** How many lines a stream keeps; older ones scroll away. */
const kept = 2000

/** logsURL is the stream of units' logs, lo logs; no units means all of them. */
export function logsURL(workspace: string, units: string[], follow: boolean) {
  return api.logsURL(workspace, units, follow)
}

/**
 * useLogLines follows one logs URL: the lines as they arrive, and the server's error when it refuses. The lines start
 * empty only with the component, so a new URL needs a new key.
 */
export function useLogLines(url: string) {
  const [lines, setLines] = useState<Line[]>([])
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let next = 0
    const source = new EventSource(url)
    source.addEventListener("line", (e: MessageEvent<string>) => {
      const { unit, line } = decode<c.LogLine>(e.data)
      const added: Line = { id: next++, unit, text: line, level: levelOf(line) }
      setLines((l) => [...l.slice(1 - kept), added])
    })
    source.addEventListener("error", (e) => {
      if (e instanceof MessageEvent && typeof e.data === "string") {
        // The server's error event carries the body every API error has.
        const body = decode<{ error: c.Error }>(e.data)
        setError(body.error.message)
        source.close()
      }
    })
    // The stream ends after the last line when not following; EventSource would otherwise open it again.
    source.addEventListener("end", () => {
      source.close()
    })

    return () => {
      source.close()
    }
  }, [url])

  return { lines, error }
}
