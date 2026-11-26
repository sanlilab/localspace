import { useEffect, useRef, useState } from "react"

import { api } from "@/api/client"
import type * as c from "@/api/contract"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldLabel } from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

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
  const units = [
    ...workspace.services.map((s) => s.name),
    ...workspace.resources.map((r) => r.name),
  ]
  const url = api.logsURL(
    workspace.name,
    unit === undefined ? [] : [unit],
    follow
  )

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-6">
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
      </div>
      {/* A new key starts a new stream with no lines. */}
      <LogStream key={url} url={url} showUnit={unit === undefined} />
    </div>
  )
}

/** LogStream shows the lines of one logs URL as they arrive; a new URL needs a new key to start empty. */
export function LogStream({
  url,
  showUnit,
}: {
  url: string
  showUnit: boolean
}) {
  const [lines, setLines] = useState<c.LogLine[]>([])
  const [error, setError] = useState<string | null>(null)
  const bottom = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const source = new EventSource(url)
    source.addEventListener("line", (e: MessageEvent<string>) => {
      const line = JSON.parse(e.data) as c.LogLine
      setLines((l) => [...l.slice(1 - kept), line])
    })
    source.addEventListener("error", (e) => {
      if (e instanceof MessageEvent && typeof e.data === "string") {
        // The server's error event carries the body every API error has.
        const body = JSON.parse(e.data) as { error: c.Error }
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

  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" })
  }, [lines])

  return (
    <>
      {error !== null && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className="h-[32rem] overflow-auto rounded-lg border bg-muted/30 p-3 font-mono text-xs leading-relaxed">
        {lines.length === 0 && (
          <p className="text-muted-foreground">No lines yet.</p>
        )}
        {lines.map((l, i) => (
          // Lines have no identity and no state; index keys only cost re-rendering when old lines drop off.
          <div key={i} className="break-all whitespace-pre-wrap">
            {showUnit && (
              <span className="text-muted-foreground">{l.unit} | </span>
            )}
            {l.line}
          </div>
        ))}
        <div ref={bottom} />
      </div>
    </>
  )
}
