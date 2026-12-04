import { CloudIcon, HomeIcon, LinkIcon } from "lucide-react"

import { FieldError } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import {
  attrRows,
  enteredWhere,
  isEnteredURL,
  localWhere,
  remoteName,
  remoteWhere,
  type UnitChoice,
} from "@/utils/remote-pick"
import type * as c from "@/types/api"
import { cn } from "cn"

const noAttrs: string[] = []

interface RemoteChoiceProps {
  /** id prefixes the ids of the controls, so labels reach them. */
  id: string
  /** unit is the service or resource the choice is for, named in the labels. */
  unit: string
  /** remotes are the template's remotes of the unit. */
  remotes: c.TemplateRemote[]
  /** declared are the attributes the unit has when it runs here, which every remote must give. */
  declared?: string[]
  /** current is the remote the workspace uses now when it was entered as a URL; its attributes fill the fields. */
  current?: c.RemoteUnit
  /** localLabel names the first choice: where the unit runs here. */
  localLabel?: string
  value: UnitChoice
  onChange: (value: UnitChoice) => void
  className?: string
}

/**
 * RemoteChoice picks where a service or resource runs: here, on one of the remotes its template lists, or at a URL
 * entered for the workspace. With a remote chosen, the unit's attributes show as fields filled with the remote's
 * values; one the remote does not give is marked, and a value typed replaces the remote's.
 */
export function RemoteChoice({
  id,
  unit,
  remotes,
  declared = noAttrs,
  current,
  localLabel = "Local",
  value,
  onChange,
  className,
}: RemoteChoiceProps) {
  const name = remoteName(value.where)
  const given =
    name === undefined
      ? value.where === enteredWhere
        ? current?.attrs
        : undefined
      : remotes.find((r) => r.name === name)?.attrs
  const rows = value.where === localWhere ? [] : attrRows(value, declared, given)
  const url = value.url.trim()

  return (
    <div className={cn("flex w-72 flex-col gap-2", className)}>
      {/* Radix puts a hidden native select after the trigger; pinned to the top, it adds no scrollbar to the table. */}
      <div className="relative [&>select]:top-0">
        <Select
          value={value.where}
          onValueChange={(where) => {
            // Typed values belong to the remote they were typed for.
            onChange({ where, url: value.url, attrs: {} })
          }}
        >
          <SelectTrigger id={id} aria-label={`Where ${unit} runs`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              <SelectItem value={localWhere}>
                <HomeIcon />
                {localLabel}
              </SelectItem>
              {remotes.map((r) => (
                <SelectItem key={r.name} value={remoteWhere(r.name)}>
                  <CloudIcon />
                  Remote: {r.name}
                </SelectItem>
              ))}
              <SelectItem value={enteredWhere}>
                <LinkIcon />
                Remote URL
              </SelectItem>
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>
      {name !== undefined && (
        <p
          className="truncate font-mono text-xs text-muted-foreground"
          title={remotes.find((r) => r.name === name)?.url}
        >
          {remotes.find((r) => r.name === name)?.url}
        </p>
      )}
      {value.where === enteredWhere && (
        <>
          <Input
            id={`${id}-url`}
            aria-label={`Remote URL of ${unit}`}
            aria-invalid={url !== "" && !isEnteredURL(url)}
            placeholder="https://host or ${secret:path}"
            value={value.url}
            onChange={(e) => {
              onChange({ ...value, url: e.target.value })
            }}
          />
          {url !== "" && !isEnteredURL(url) && (
            <FieldError>A URL with a scheme, such as https://host, or one {"${secret:path}"}.</FieldError>
          )}
        </>
      )}
      {rows.map((row) => (
        <label key={row.name} className="flex flex-col gap-1 text-xs">
          <span className="flex items-baseline gap-2 font-mono">
            {row.name}
            {row.missing && <span className="font-sans font-medium text-destructive">missing: type a value</span>}
          </span>
          <Input
            aria-label={`${row.name} of ${unit}`}
            aria-invalid={row.missing}
            value={row.value}
            placeholder={row.hint}
            onChange={(e) => {
              // Typed back to the remote's own value: nothing to replace.
              const rest = Object.entries(value.attrs).filter(([k]) => k !== row.name)
              const attrs = Object.fromEntries(
                e.target.value === row.prefill ? rest : [...rest, [row.name, e.target.value]]
              )

              onChange({ ...value, attrs })
            }}
          />
        </label>
      ))}
    </div>
  )
}
