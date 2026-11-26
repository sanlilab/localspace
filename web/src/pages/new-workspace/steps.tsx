import { UsersIcon } from "lucide-react"
import { Controller, type Control } from "react-hook-form"

import type * as c from "@/api/contract"
import { BranchPicker } from "@/components/branch-picker"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldContent, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { byTemplate, type Form } from "@/pages/new-workspace/form"
import { shareNotice, type Sharable } from "@/pages/new-workspace/sharing"

/** UnitLabel leads with the service or resource name; what it comes from is the line below. */
function UnitLabel({ htmlFor, name, detail }: { htmlFor: string; name: string; detail: string }) {
  return (
    <FieldContent className="w-48 flex-none">
      <FieldLabel htmlFor={htmlFor}>{name}</FieldLabel>
      <FieldDescription className="text-xs">{detail}</FieldDescription>
    </FieldContent>
  )
}

interface WorkspaceStepProps {
  control: Control<Form>
  templates: c.TemplateSummary[]
  loading: boolean
}

/** WorkspaceStep holds lo new's arguments: the template, the name and the branch word. */
export function WorkspaceStep({ control, templates, loading }: WorkspaceStepProps) {
  return (
    <FieldGroup>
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
  sharable: Sharable[]
  control: Control<Form>
}

/**
 * ServicesStep picks the code each service runs, a branch of its repo or a checkout on disk. When another workspace
 * already runs a shareable service on the branch picked, a notice below it asks whether to share that one.
 */
export function ServicesStep({ template, branches, sharable, control }: ServicesStepProps) {
  return (
    <FieldGroup>
      {template.services.map((s) => {
        const repo = branches.find((b) => b.repo === s.repo)
        const offer = sharable.find((o) => o.service.name === s.name)

        return (
          <Field key={s.name} orientation="horizontal" className="items-start">
            <ServiceCell htmlFor={`pick-${s.name}`} service={s} />
            <div className="flex w-52 flex-none items-center gap-2">
              <RepoAvatar remote={repo?.remote} name={s.repo} />
              <span className="truncate text-sm">{s.repo}</span>
            </div>
            <FieldContent>
              <Controller
                control={control}
                name={`picks.${s.repo}`}
                render={({ field }) => (
                  <BranchPicker
                    id={`pick-${s.name}`}
                    value={field.value ?? ""}
                    onChange={field.onChange}
                    branches={repo?.branches ?? []}
                    fallback={repo === undefined || repo.default === "" ? template.defaultRef : repo.default}
                  />
                )}
              />
              {repo?.problem && <FieldError>{repo.problem}</FieldError>}
              {offer && <ShareNotice offer={offer} control={control} />}
            </FieldContent>
          </Field>
        )
      })}
    </FieldGroup>
  )
}

/** ServiceCell is a service as the services table shows it: its logo, its name, and what it runs as. */
function ServiceCell({ htmlFor, service: s }: { htmlFor: string; service: c.TemplateService }) {
  return (
    <div className="flex w-56 flex-none items-center gap-2.5">
      <ServiceLogo framework={s.framework} run={s.run} />
      <div className="min-w-0">
        <FieldLabel htmlFor={htmlFor}>{s.name}</FieldLabel>
        <div className="truncate text-xs text-muted-foreground">
          {frameworkLabel(s.framework, s.run)}
          {s.port === undefined ? "" : ` · :${String(s.port)}`}
        </div>
      </div>
    </div>
  )
}

/** ShareNotice says who runs a shareable service on the picked branch and asks whether to share it. */
function ShareNotice({ offer, control }: { offer: Sharable; control: Control<Form> }) {
  const s = offer.service

  return (
    <Controller
      control={control}
      name={`shared.${s.name}`}
      render={({ field }) => (
        <div className="flex items-start gap-3 rounded-lg border border-emerald-600/30 bg-emerald-50 p-3 dark:bg-emerald-950/30">
          <UsersIcon className="mt-0.5 size-4 flex-none text-emerald-600" />
          <div className="flex flex-col gap-2 text-sm">
            <p>{shareNotice(offer)}</p>
            <Field orientation="horizontal">
              <Checkbox
                id={`shared-${s.name}`}
                checked={field.value ?? s.shared}
                onCheckedChange={(v) => {
                  field.onChange(v === true)
                }}
              />
              <FieldLabel htmlFor={`shared-${s.name}`}>Share {s.name}</FieldLabel>
            </Field>
          </div>
        </div>
      )}
    />
  )
}

/** ResourcesStep decides where each resource keeps its data. */
export function ResourcesStep({ template, control }: { template: c.TemplateSummary; control: Control<Form> }) {
  if (template.resources.length === 0) {
    return <p className="text-sm text-muted-foreground">{template.name} has no resources.</p>
  }

  return (
    <FieldGroup>
      {template.resources.map((r) => (
        <Controller
          key={r.name}
          control={control}
          name={`isolation.${r.name}`}
          render={({ field }) => (
            <Field orientation="horizontal">
              <UnitLabel htmlFor={`isolation-${r.name}`} name={r.name} detail={r.kind} />
              <Select value={field.value ?? byTemplate} onValueChange={field.onChange}>
                <SelectTrigger id={`isolation-${r.name}`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value={byTemplate}>As the template says</SelectItem>
                    <SelectItem value="instance">Own instance</SelectItem>
                    <SelectItem value="database">Database on a shared server</SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          )}
        />
      ))}
    </FieldGroup>
  )
}

/** StartStep holds the env overrides and whether to start the workspace right away. */
export function StartStep({ control }: { control: Control<Form> }) {
  return (
    <FieldGroup>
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
