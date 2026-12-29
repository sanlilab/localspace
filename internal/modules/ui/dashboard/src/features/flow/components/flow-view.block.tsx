import { SlidersHorizontalIcon, XIcon } from "lucide-react"

import { FacetChecks } from "@/components/data-table/facet-checks.block"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Switch } from "@/components/ui/switch"
import type { Filters } from "@/features/flow/utils/filters.types"

interface FlowViewProps {
  filters: Filters
  onFilters: (filters: Filters) => void
  /** workspaces are the names to choose from. */
  workspaces: string[]
  motion: boolean
  onMotion: (on: boolean) => void
}

/** FlowView is the button over the graph that opens how to draw it: what to leave out, and whether dots move. */
export function FlowView({ filters, onFilters, workspaces, motion, onMotion }: FlowViewProps) {
  const on = [
    filters.running,
    filters.resources === false,
    filters.remotes === false,
    filters.external === false,
    filters.workspace,
  ].filter(Boolean).length

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm" className="bg-background shadow-sm dark:bg-background">
          <SlidersHorizontalIcon data-icon="inline-start" />
          View
          {on > 0 && (
            <Badge variant="secondary">
              {on} <span className="sr-only">filters</span>
            </Badge>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 gap-4 p-4">
        <Toggle id="flow-motion" label="Animation" checked={motion} onChange={onMotion} />
        <Toggle
          id="flow-running"
          label="Only running"
          checked={filters.running === true}
          onChange={(v) => {
            onFilters({ ...filters, running: v ? true : undefined })
          }}
        />
        <Toggle
          id="flow-resources"
          label="Resources"
          checked={filters.resources !== false}
          onChange={(v) => {
            onFilters({ ...filters, resources: v ? undefined : false })
          }}
        />
        <Toggle
          id="flow-remotes"
          label="Remotes"
          checked={filters.remotes !== false}
          onChange={(v) => {
            onFilters({ ...filters, remotes: v ? undefined : false })
          }}
        />
        <Toggle
          id="flow-external"
          label="External"
          checked={filters.external !== false}
          onChange={(v) => {
            onFilters({ ...filters, external: v ? undefined : false })
          }}
        />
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
        {on > 0 && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              onFilters({})
            }}
          >
            <XIcon data-icon="inline-start" />
            Clear
          </Button>
        )}
      </PopoverContent>
    </Popover>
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
