import { InfoIcon } from "lucide-react"
import { Controller, useWatch, type Control } from "react-hook-form"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { BranchPicker } from "@/features/new-workspace/components/branch-picker"
import { RepoAvatar } from "@/components/repo-avatar"
import { FieldError } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { ExternalParts } from "@/features/new-workspace/components/external-parts"
import { UnitRemote } from "@/features/new-workspace/components/unit-remote"
import { runsHere, type Form } from "@/features/new-workspace/utils/form"
import { shareNotice, shareSummary, type Sharable } from "@/features/new-workspace/utils/sharing"

interface ServicesStepProps {
  template: c.TemplateSummary
  branches: c.RepoBranches[]
  /** loading is true until the branches arrive; the pickers and avatars that need them show skeletons meanwhile. */
  loading: boolean
  sharable: Sharable[]
  control: Control<Form>
}

/**
 * ServicesStep picks the code each repository runs, a branch or a checkout on disk; every service of a repository
 * runs from it. When another workspace already runs a shareable service on the branch picked, its row offers to share
 * it.
 */
export function ServicesStep({ template, branches, loading, sharable, control }: ServicesStepProps) {
  const remote = useWatch({ control, name: "remote" })

  return (
    <div className="flex flex-col gap-8">
      <Table className="w-auto">
        <TableHeader>
          <TableRow>
            <TableHead className="pr-10">Source</TableHead>
            <TableHead>Branch</TableHead>
            <TableHead className="pl-10">Sharing</TableHead>
            <TableHead>Runs</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {template.repos.map((name) => {
            const repo = branches.find((b) => b.repo === name)
            const services = template.services.filter((s) => s.repo === name)

            return (
              <TableRow key={name} className="hover:bg-transparent">
                <TableCell className="pr-10 align-top">
                  <label htmlFor={`pick-${name}`} className="flex items-center gap-2">
                    <Skeleton loading={loading} label={`Loading ${name}`}>
                      <RepoAvatar remote={repo?.remote} name={name} />
                    </Skeleton>
                    <span className="text-sm font-medium">{name}</span>
                  </label>
                </TableCell>
                <TableCell className="w-80 align-top">
                  <Skeleton loading={loading} label={`Loading the branches of ${name}`}>
                    <Controller
                      control={control}
                      name={`picks.${name}`}
                      render={({ field }) => (
                        <BranchPicker
                          id={`pick-${name}`}
                          value={field.value ?? ""}
                          onChange={field.onChange}
                          branches={repo?.branches ?? []}
                          fallback={repo === undefined || repo.default === "" ? template.defaultRef : repo.default}
                        />
                      )}
                    />
                  </Skeleton>
                  {repo?.problem && <FieldError>{repo.problem}</FieldError>}
                </TableCell>
                <TableCell className="w-96 pl-10 align-top">
                  <div className="flex flex-col gap-2">
                    {services.map((s) => (
                      <ShareCell
                        key={s.name}
                        service={s}
                        named={services.length > 1}
                        offer={sharable.find((o) => o.service.name === s.name)}
                        control={control}
                        elsewhere={!runsHere({ remote }, s.name, s.defaultRemote)}
                      />
                    ))}
                  </div>
                </TableCell>
                <TableCell className="align-top">
                  <div className="flex flex-col gap-3">
                    {services.map((s) => (
                      <UnitRemote key={s.name} control={control} unit={s} declared={s.attrs} labeled />
                    ))}
                  </div>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <ExternalParts template={template} control={control} />
    </div>
  )
}

interface ShareCellProps {
  service: c.TemplateService
  /** named puts the service's name in the label, for a repository that runs several. */
  named: boolean
  offer: Sharable | undefined
  control: Control<Form>
  /** elsewhere says the service runs on a remote, which nothing here shares. */
  elsewhere: boolean
}

/** ShareCell offers to share a service another workspace runs on the picked branch; the rest get their own copy. */
function ShareCell({ service: s, named, offer, control, elsewhere }: ShareCellProps) {
  if (elsewhere) {
    return <span className="text-sm text-muted-foreground">Runs elsewhere{named ? `: ${s.name}` : ""}</span>
  }

  if (offer === undefined) {
    return <span className="text-sm text-muted-foreground">Own copy{named ? ` of ${s.name}` : ""}</span>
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
              {named ? `Share ${s.name}` : "Share"}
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
