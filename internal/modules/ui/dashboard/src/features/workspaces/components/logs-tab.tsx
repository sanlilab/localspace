import { useState, type ReactNode } from "react"

import { LogView } from "@/components/terminal/log-view"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldLabel } from "@/components/ui/field"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { logsURL, useLogLines } from "@/features/workspaces/api/logs"
import type * as c from "@/types/api"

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
  const url = logsURL(workspace.name, unit === undefined ? [] : [unit], follow)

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

  // The view stays as the URL changes, so it stays on full screen too.
  return <LogStream url={url} showUnit={unit === undefined} extra={controls} />
}

interface LogStreamProps {
  url: string
  showUnit: boolean
  extra?: ReactNode
}

/** LogStream shows the lines of one logs URL as they arrive, from none again when the URL changes. */
export function LogStream({ url, showUnit, extra }: LogStreamProps) {
  const { lines, error } = useLogLines(url)

  return (
    <div className="flex flex-col gap-3">
      {error !== null && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <LogView lines={lines} showUnit={showUnit} extra={extra} source={url} />
    </div>
  )
}
