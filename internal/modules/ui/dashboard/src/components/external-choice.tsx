import { BoxesIcon, CloudIcon, LinkIcon, ListOrderedIcon } from "lucide-react"
import type { ReactNode } from "react"

import { useWorkspaces } from "@/api/workspaces"
import { ChoiceSelect, EnteredURL } from "@/components/choice-fields"
import { SelectItem } from "@/components/ui/select"
import { autoWhere, enteredWhere, remoteWhere, workspaceWhere, type UnitChoice } from "@/utils/remote-pick"
import type * as c from "@/types/api"
import { cn } from "cn"

interface ExternalChoiceProps {
  /** id prefixes the ids of the controls, so labels reach them. */
  id: string
  /** part is the external part the choice is for, named in the labels. */
  part: string
  /** sources are the sources the template lists for the part, in the order it tries them. */
  sources: c.TemplateSource[]
  /** exclude is a workspace that is not offered, such as the one the part belongs to. */
  exclude?: string
  value: UnitChoice
  onChange: (value: UnitChoice) => void
  className?: string
}

interface Option {
  value: string
  label: string
  icon: ReactNode
}

/** sourceText reads one source of the template: a workspace of a template on a ref, or a remote. */
function sourceText(s: c.TemplateSource) {
  if (s.template) {
    return `${s.template} on ${s.ref && s.ref !== "same" ? s.ref : "the same branch"}`
  }

  return s.name ?? s.url ?? ""
}

/**
 * ExternalChoice picks what an external part reaches: the order of the template's sources (Auto), a workspace on this
 * machine made from a template the sources name, a named remote of the template, or a URL entered for the workspace.
 */
export function ExternalChoice({ id, part, sources, exclude, value, onChange, className }: ExternalChoiceProps) {
  const workspaces = useWorkspaces().data ?? []
  const templates = new Set(sources.flatMap((s) => (s.template ? [s.template] : [])))
  const options: Option[] = [
    { value: autoWhere, label: "Auto", icon: <ListOrderedIcon /> },
    ...workspaces
      .filter((w) => templates.has(w.template) && w.name !== exclude)
      .map((w) => ({ value: workspaceWhere(w.name), label: `Workspace: ${w.name}`, icon: <BoxesIcon /> })),
    ...sources.flatMap((s) =>
      s.name && !s.template ? [{ value: remoteWhere(s.name), label: `Remote: ${s.name}`, icon: <CloudIcon /> }] : []
    ),
    { value: enteredWhere, label: "Remote URL", icon: <LinkIcon /> },
  ]
  // A pick the lists above no longer hold, such as a workspace since removed, still shows what is set.
  if (!options.some((o) => o.value === value.where)) {
    options.push({ value: value.where, label: value.where, icon: <BoxesIcon /> })
  }

  return (
    <div className={cn("flex w-72 flex-col gap-2", className)}>
      <ChoiceSelect
        id={id}
        label={`Source of ${part}`}
        value={value.where}
        onChange={(where) => {
          onChange({ where, url: value.url, attrs: {} })
        }}
      >
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.icon}
            {o.label}
          </SelectItem>
        ))}
      </ChoiceSelect>
      {value.where === autoWhere && (
        <p className="text-xs text-muted-foreground">
          The first available of: {sources.map((s) => sourceText(s)).join(", then ")}.
        </p>
      )}
      {value.where === enteredWhere && (
        <EnteredURL
          id={`${id}-url`}
          label={`URL of ${part}`}
          value={value.url}
          onChange={(u) => {
            onChange({ ...value, url: u })
          }}
        />
      )}
    </div>
  )
}
