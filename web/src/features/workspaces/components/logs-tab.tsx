import { useEffect, useState, type ReactNode } from "react"

import { api } from "@/lib/api-client"
import type * as c from "@/types/api"
import { decode } from "@/lib/decode"
import { levelOf, type Line } from "@/components/terminal/log-terminal"
import { LogView } from "@/components/terminal/log-view"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldLabel } from "@/components/ui/field"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"

/** How many lines the view keeps; older ones scroll away. */
const kept = 2000
const all = "*"

interface LogsProps {
  workspace: c.Workspace
  unit: string | undefined
  onUnit: (unit: string | undefined) => void
}

/** LogsTab is `lo logs`: the last lines of every unit or one, followed as they are written. */
export function LogsTab({ workspace, unit, onUnit }: LogsProps) {
  const [follow, setFollow] = useState(true)
  const units = [...workspace.services.map((s) => s.name), ...workspace.resources.map((r) => r.name)]
  const url = api.logsURL(workspace.name, unit === undefined ? [] : [unit], follow)

  const controls = (
    <>
      <Select
        value={unit ?? all}
        onValueChange={(v) => {
          onUnit(v === all ? undefined : v)
        }}
      >
        <SelectTrigger className="w-56" aria-label="Unit">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            <SelectItem value={all}>Every unit</SelectItem>
            {units.map((u) => (
              <SelectItem key={u} value={u}>
                {u}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
      <Field orientation="horizontal" className="w-auto">
        <Checkbox
          id="follow"
          checked={follow}
          onCheckedChange={(v) => {
            setFollow(v === true)
          }}
        />
        <FieldLabel htmlFor="follow">Follow</FieldLabel>
      </Field>
    </>
  )

  // A new key starts a new stream with no lines.
  return <LogStream key={url} url={url} showUnit={unit === undefined} extra={controls} />
}

interface LogStreamProps {
  url: string
  showUnit: boolean
  extra?: ReactNode
}

/** LogStream shows the lines of one logs URL as they arrive; a new URL needs a new key to start empty. */
export function LogStream({ url, showUnit, extra }: LogStreamProps) {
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

  return (
    <div className="flex flex-col gap-3">
      {error !== null && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <LogView lines={lines} showUnit={showUnit} extra={extra} />
    </div>
  )
}
