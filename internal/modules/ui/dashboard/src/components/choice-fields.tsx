import type { ReactNode } from "react"

import { FieldError } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectTrigger, SelectValue } from "@/components/ui/select"
import { isEnteredURL } from "@/utils/remote-pick"

interface ChoiceSelectProps {
  id: string
  label: string
  value: string
  onChange: (value: string) => void
  /** children are the SelectItems. */
  children: ReactNode
}

/** ChoiceSelect is the menu of a choice of where a unit runs or what an external part reaches. */
export function ChoiceSelect({ id, label, value, onChange, children }: ChoiceSelectProps) {
  return (
    // Radix puts a hidden native select after the trigger; pinned to the top, it adds no scrollbar to the table.
    <div className="relative [&>select]:top-0">
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger id={id} aria-label={label} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>{children}</SelectGroup>
        </SelectContent>
      </Select>
    </div>
  )
}

interface EnteredURLProps {
  id: string
  label: string
  value: string
  onChange: (value: string) => void
}

/** EnteredURL is the field for a URL entered for the workspace, which says when it is not one. */
export function EnteredURL({ id, label, value, onChange }: EnteredURLProps) {
  const url = value.trim()

  return (
    <>
      <Input
        id={id}
        aria-label={label}
        aria-invalid={url !== "" && !isEnteredURL(url)}
        placeholder="https://host or ${secret:path}"
        value={value}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      />
      {url !== "" && !isEnteredURL(url) && (
        <FieldError>A URL with a scheme, such as https://host, or one {"${secret:path}"}.</FieldError>
      )}
    </>
  )
}
