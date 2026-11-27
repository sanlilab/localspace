import { BoxIcon, FileCogIcon, InfoIcon, ServerIcon } from "lucide-react"
import { Controller, type Control } from "react-hook-form"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { BranchPicker } from "@/features/new-workspace/components/branch-picker"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Textarea } from "@/components/ui/textarea"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { byTemplate, type Form } from "@/features/new-workspace/utils/form"
import { shareNotice, shareSummary, type Sharable } from "@/features/new-workspace/utils/sharing"

interface WorkspaceStepProps {
  control: Control<Form>
  templates: c.TemplateSummary[]
  loading: boolean
}

/** WorkspaceStep holds lo new's arguments: the template, the name and the branch word. */
export function WorkspaceStep({ control, templates, loading }: WorkspaceStepProps) {
  return (
    <FieldGroup className="max-w-xl">
      <Controller
        control={control}
        name="template"
        render={({ field, fieldState }) => (
          <Field data-invalid={fieldState.invalid}>
            <FieldLabel htmlFor="template">Template</FieldLabel>
            <Select value={field.value} onValueChange={field.onChange}>
              <SelectTrigger id="template" aria-invalid={fieldState.invalid}>
                <SelectValue placeholder={loading ? "Loading templates" : "Pick a template"} />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {templates.map((t) => (
                    <SelectItem key={t.name} value={t.name}>
                      {t.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <FieldDescription>The services, resources and defaults the workspace copies.</FieldDescription>
            {fieldState.error && <FieldError>{fieldState.error.message}</FieldError>}
          </Field>
        )}
      />
      <Controller
        control={control}
        name="name"
        render={({ field, fieldState }) => (
          <Field data-invalid={fieldState.invalid}>
            <FieldLabel htmlFor="name">Name</FieldLabel>
            <Input id="name" placeholder="shop-a" aria-invalid={fieldState.invalid} {...field} />
            <FieldDescription>Used in URLs and container names; letters, digits, dots and dashes.</FieldDescription>
            {fieldState.error && <FieldError>{fieldState.error.message}</FieldError>}
          </Field>
        )}
      />
      <Controller
        control={control}
        name="match"
        render={({ field }) => (
          <Field>
            <FieldLabel htmlFor="match">Match branches</FieldLabel>
            <Input id="match" placeholder="checkout-redesign" {...field} />
            <FieldDescription>
              One word for a feature that spans repos: each repo takes its only branch whose name contains it, and the
              others stay on the default. The next step shows what each service takes.
            </FieldDescription>
          </Field>
        )}
      />
    </FieldGroup>
  )
}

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
  return (
    <Table className="w-auto">
      <TableHeader>
        <TableRow>
          <TableHead className="pr-10">Source</TableHead>
          <TableHead>Branch</TableHead>
          <TableHead className="pl-10">Sharing</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {template.repos.map((name) => {
          const repo = branches.find((b) => b.repo === name)
          const services = template.services.filter((s) => s.repo === name)

          return (
            <TableRow key={name} className="hover:bg-transparent">
              <TableCell className="pr-10">
                <label htmlFor={`pick-${name}`} className="flex items-center gap-2">
                  <Skeleton loading={loading} label={`Loading ${name}`}>
                    <RepoAvatar remote={repo?.remote} name={name} />
                  </Skeleton>
                  <span className="text-sm font-medium">{name}</span>
                </label>
              </TableCell>
              <TableCell className="w-80">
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
              <TableCell className="w-96 pl-10">
                <div className="flex flex-col gap-2">
                  {services.map((s) => (
                    <ShareCell
                      key={s.name}
                      service={s}
                      named={services.length > 1}
                      offer={sharable.find((o) => o.service.name === s.name)}
                      control={control}
                    />
                  ))}
                </div>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

interface ShareCellProps {
  service: c.TemplateService
  /** named puts the service's name in the label, for a repository that runs several. */
  named: boolean
  offer: Sharable | undefined
  control: Control<Form>
}

/** ShareCell offers to share a service another workspace runs on the picked branch; the rest get their own copy. */
function ShareCell({ service: s, named, offer, control }: ShareCellProps) {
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

/** ResourcesStep decides where each resource keeps its data, as a table like the workspace's resources. */
export function ResourcesStep({ template, control }: { template: c.TemplateSummary; control: Control<Form> }) {
  if (template.resources.length === 0) {
    return <p className="text-sm text-muted-foreground">{template.name} has no resources.</p>
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Isolation</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {template.resources.map((r) => (
          <TableRow key={r.name} className="hover:bg-transparent">
            <TableCell>
              <div className="flex items-center gap-2.5">
                <FrameworkLogo framework={r.kind} />
                <div>
                  <label htmlFor={`isolation-${r.name}`} className="font-medium">
                    {r.name}
                  </label>
                  <div className="text-xs text-muted-foreground">{frameworkLabel(r.kind)}</div>
                </div>
              </div>
            </TableCell>
            {/* Radix puts a hidden native select after the trigger; pinned to the top here, it no longer hangs below
                the last row and gives the table a scrollbar. */}
            <TableCell className="relative w-80 [&>select]:top-0">
              <Controller
                control={control}
                name={`isolation.${r.name}`}
                render={({ field }) => (
                  <Select value={field.value ?? byTemplate} onValueChange={field.onChange}>
                    <SelectTrigger id={`isolation-${r.name}`} className="w-72">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem value={byTemplate}>
                          <FileCogIcon />
                          As the template says
                        </SelectItem>
                        <SelectItem value="instance">
                          <BoxIcon />
                          Own instance
                        </SelectItem>
                        <SelectItem value="database">
                          <ServerIcon />
                          Database on a shared server
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                )}
              />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** StartStep holds the env overrides and whether to start the workspace right away. */
export function StartStep({ control }: { control: Control<Form> }) {
  return (
    <FieldGroup className="max-w-2xl">
      <Controller
        control={control}
        name="env"
        render={({ field, fieldState }) => (
          <Field data-invalid={fieldState.invalid}>
            <FieldLabel htmlFor="env">Env overrides</FieldLabel>
            <Textarea
              id="env"
              className="font-mono"
              placeholder="booking.LOG_LEVEL=debug"
              aria-invalid={fieldState.invalid}
              {...field}
            />
            <FieldDescription>One service.KEY=value per line.</FieldDescription>
            {fieldState.error && <FieldError>{fieldState.error.message}</FieldError>}
          </Field>
        )}
      />
      <Controller
        control={control}
        name="start"
        render={({ field }) => (
          <Field orientation="horizontal">
            <Checkbox
              id="start"
              checked={field.value}
              onCheckedChange={(v) => {
                field.onChange(v === true)
              }}
            />
            <FieldLabel htmlFor="start">Start it after creating it</FieldLabel>
          </Field>
        )}
      />
    </FieldGroup>
  )
}
