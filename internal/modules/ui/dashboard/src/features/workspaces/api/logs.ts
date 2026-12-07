import { useEffect, useState } from "react"

import { levelOf, type Line } from "@/components/terminal/log-terminal"
import { api } from "@/lib/api-client"
import { decode } from "@/lib/decode"
import { withSession } from "@/lib/session.store"
import type * as c from "@/types/api"

/** How many lines a stream keeps; older ones scroll away. */
const kept = 2000

/** logsURL is the stream of units' logs, lo logs; no units means all of them. */
export function logsURL(workspace: string, units: string[], follow: boolean) {
  return api.logsURL(workspace, units, follow)
}

/** none is the lines of a stream that has sent nothing yet; one array, so it reads as unchanged. */
const none: Line[] = []

/**
 * useLogLines follows one logs URL: the lines as they arrive, and the server's error when it refuses. Another URL
 * starts over with no lines.
 */
export function useLogLines(url: string) {
  // The stream is the URL's lines; another URL starts it over as it renders, before its source opens.
  const [stream, setStream] = useState<{ url: string; lines: Line[]; error: string | null }>({
    url,
    lines: none,
    error: null,
  })
  if (stream.url !== url) {
    setStream({ url, lines: none, error: null })
  }

  useEffect(() => {
    let next = 0
    const source = new EventSource(withSession(url))
    source.addEventListener("line", (e: MessageEvent<string>) => {
      const { unit, line } = decode<c.LogLine>(e.data)
      const added: Line = { id: next++, unit, text: line, level: levelOf(line) }
      setStream((s) => ({ ...s, lines: [...s.lines.slice(1 - kept), added] }))
    })
    source.addEventListener("error", (e) => {
      if (e instanceof MessageEvent && typeof e.data === "string") {
        // The server's error event carries the body every API error has.
        const body = decode<{ error: c.Error }>(e.data)
        setStream((s) => ({ ...s, error: body.error.message }))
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

  return stream
}
