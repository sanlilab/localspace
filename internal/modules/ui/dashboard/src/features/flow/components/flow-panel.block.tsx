import { SlidersHorizontalIcon, XIcon } from "lucide-react"

import { FacetChecks } from "@/components/data-table/facet-checks.block"
import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import type { Filters } from "@/features/flow/utils/filters.types"

interface FlowPanelProps {
  open: boolean
  onOpen: (open: boolean) => void
  filters: Filters
  onFilters: (filters: Filters) => void
  /** workspaces are the names to choose from. */
  workspaces: string[]
  motion: boolean
  onMotion: (on: boolean) => void
}

/** switches are the filters that are on unless the URL says false. */
const switches = [
  { id: "running", label: "Only running" },
  { id: "resources", label: "Resources" },
  { id: "remotes", label: "Remotes" },
  { id: "external", label: "External" },
] as const

/** FlowPanel says how to draw the graph: whether dots move, and what to leave out. Its button closes and opens it. */
export function FlowPanel({ open, onOpen, filters, onFilters, workspaces, motion, onMotion }: FlowPanelProps) {
  const changed = switches.some((s) => filters[s.id] === false) || filters.workspace !== undefined
  const label = open ? "Hide the view panel" : "Show the view panel"

  return (
    <div className="flex flex-col items-end gap-2">
      <Button
        variant="outline"
        size="icon-sm"
        className="relative bg-background shadow-sm aria-expanded:bg-muted dark:bg-background"
        aria-expanded={open}
        aria-label={label}
        title={label}
        onClick={() => {
          onOpen(!open)
        }}
      >
        <SlidersHorizontalIcon />
        {changed && !open && (
          <span className="absolute -top-0.5 -right-0.5 size-2 rounded-full bg-primary">
            <span className="sr-only">The filters are changed</span>
          </span>
        )}
      </Button>
      {open && (
        <div className="flex w-60 flex-col gap-3.5 rounded-lg bg-popover p-3.5 text-sm text-popover-foreground shadow-md ring-1 ring-foreground/10">
          <Toggle id="flow-motion" label="Animation" checked={motion} onChange={onMotion} />
          {switches.map((s) => (
            <Toggle
              key={s.id}
              id={`flow-${s.id}`}
              label={s.label}
              checked={filters[s.id] !== false}
              onChange={(v) => {
                onFilters({ ...filters, [s.id]: v ? undefined : false })
              }}
            />
          ))}
          {workspaces.length > 1 && (
            <FacetChecks
              menu={{
                id: "workspace",
                label: "Workspaces",
                all: "All workspaces",
                options: workspaces,
                chosen: filters.workspace ?? [],
                onChange: (names) => {
                  onFilters({ ...filters, workspace: names.length > 0 ? names : undefined })
                },
              }}
            />
          )}
          {changed && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                onFilters({})
              }}
            >
              <XIcon data-icon="inline-start" />
              Reset
            </Button>
          )}
        </div>
      )}
    </div>
  )
}

interface ToggleProps {
  id: string
  label: string
  checked: boolean
  onChange: (on: boolean) => void
}

function Toggle({ id, label, checked, onChange }: ToggleProps) {
  return (
    <Field orientation="horizontal">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Switch id={id} checked={checked} onCheckedChange={onChange} />
    </Field>
  )
}
