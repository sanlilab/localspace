import { InfoIcon } from "lucide-react"
import { Controller, useController, useWatch, type Control } from "react-hook-form"

import { Checkbox } from "@/components/ui/checkbox"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { UnitCell } from "@/components/unit-cell"
import { NeedsAlert } from "@/features/new-workspace/components/needs-alert"
import { Runs } from "@/features/new-workspace/components/runs.block"
import { ServiceList } from "@/features/new-workspace/components/service-list.block"
import { runsHere, type Form } from "@/features/new-workspace/utils/form"
import { shareNotice, shareSummary, type Sharable } from "@/features/new-workspace/utils/sharing"
import type * as c from "@/types/api"
import { unmet, withNeeds } from "@/utils/selection.util"

interface TemplateServicesProps {
  template: c.TemplateSummary
  sharable: Sharable[]
  control: Control<Form>
}

/**
 * TemplateServices is a row for each service of the template: whether the workspace gets it, whether it shares a copy
 * that another workspace runs, and where it runs.
 */
export function TemplateServices({ template, sharable, control }: TemplateServicesProps) {
  const remote = useWatch({ control, name: "remote" })
  const { field: omit } = useController({ control, name: "omit" })
  // A name left from another template says nothing about this one.
  const left = template.services.map((x) => x.name).filter((name) => omit.value.includes(name))
  const here = (s: c.TemplateService) => runsHere({ remote }, s.name, s.defaultRemote)
  const missing = unmet(template, left, here)
  const completed = withNeeds(template, left, here)

  return (
    <>
      <ServiceList
        services={template.services}
        nameOf={(s) => s.name}
        facet={{ id: "repo", label: "Repo", all: "All repos", options: template.repos, value: (s) => s.repo }}
      >
        {(rows) => (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-0">
                  <Checkbox
                    aria-label="Select all services"
                    checked={
                      left.length === 0 ? true : left.length < template.services.length ? "indeterminate" : false
                    }
                    onCheckedChange={(all) => {
                      omit.onChange(all === true ? [] : template.services.map((s) => s.name))
                    }}
                  />
                </TableHead>
                <TableHead>Service</TableHead>
                <TableHead>Repo</TableHead>
                <TableHead>Sharing</TableHead>
                <TableHead>Runs</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((s) => (
                <ServiceRow
                  key={s.name}
                  service={s}
                  offer={sharable.find((o) => o.service.name === s.name)}
                  control={control}
                  elsewhere={!here(s)}
                  selected={!left.includes(s.name)}
                  onSelect={(on) => {
                    omit.onChange(on ? left.filter((name) => name !== s.name) : [...left, s.name])
                  }}
                />
              ))}
            </TableBody>
          </Table>
        )}
      </ServiceList>
      {left.length === template.services.length && left.length > 0 && (
        <p className="text-sm text-destructive">Select at least one service.</p>
      )}
      {missing.length > 0 && (
        <NeedsAlert
          unmet={missing}
          add={left.filter((s) => !completed.includes(s))}
          onAdd={() => {
            omit.onChange(completed)
          }}
        />
      )}
    </>
  )
}

interface ServiceRowProps extends ShareCellProps {
  selected: boolean
  onSelect: (selected: boolean) => void
}

/** ServiceRow is a service with whether the workspace gets it, and when it does, how it is shared and where it runs. */
function ServiceRow({ selected, onSelect, ...share }: ServiceRowProps) {
  const s = share.service

  return (
    <TableRow className="hover:bg-transparent">
      <TableCell className="align-top">
        <Checkbox
          aria-label={`Select ${s.name}`}
          checked={selected}
          onCheckedChange={(on) => {
            onSelect(on === true)
          }}
        />
      </TableCell>
      <TableCell className="align-top">
        <UnitCell framework={s.framework} run={s.run} name={s.name} />
      </TableCell>
      <TableCell className="align-top text-muted-foreground">{s.repo}</TableCell>
      {selected ? (
        <>
          <TableCell className="align-top">
            <ShareCell {...share} />
          </TableCell>
          <TableCell className="align-top">
            <Runs service={s} control={share.control} />
          </TableCell>
        </>
      ) : (
        <TableCell colSpan={2} className="align-top text-muted-foreground">
          Not in the workspace
        </TableCell>
      )}
    </TableRow>
  )
}

interface ShareCellProps {
  service: c.TemplateService
  offer: Sharable | undefined
  control: Control<Form>
  /** elsewhere says the service runs on a remote, which nothing here shares. */
  elsewhere: boolean
}

/** ShareCell offers to share a service another workspace runs on the picked branch; the rest get their own copy. */
function ShareCell({ service: s, offer, control, elsewhere }: ShareCellProps) {
  if (elsewhere) {
    return <span className="text-sm text-muted-foreground">Runs elsewhere</span>
  }

  if (offer === undefined) {
    return <span className="text-sm text-muted-foreground">Own copy</span>
  }

  return (
    <Controller
      control={control}
      name={`shared.${s.name}`}
      render={({ field }) => (
        <div className="flex items-center gap-2.5">
          <Switch
            id={`shared-${s.name}`}
            checked={field.value ?? s.shared}
            onCheckedChange={(v) => {
              field.onChange(v)
            }}
          />
          <div className="min-w-0">
            <label htmlFor={`shared-${s.name}`} className="flex items-center gap-1 text-sm font-medium">
              Share
              <Tooltip>
                <TooltipTrigger asChild>
                  <InfoIcon className="size-3.5 text-muted-foreground" />
                </TooltipTrigger>
                <TooltipContent className="max-w-xs">{shareNotice(offer)}</TooltipContent>
              </Tooltip>
            </label>
            <div className="text-xs text-muted-foreground">{shareSummary(offer)}</div>
          </div>
        </div>
      )}
    />
  )
}
