import type { ReactNode } from "react"
import { Controller, type Control } from "react-hook-form"

import type * as c from "@/api/contract"
import { BranchPicker } from "@/components/branch-picker"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldContent, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { byTemplate, type Form } from "@/pages/new-workspace/form"
import { whoRuns, type Sharable } from "@/pages/new-workspace/sharing"

/** Section is one card of the form: what it decides, and why it matters, above its fields. */
function Section({ title, description, children }: { title: string; description: ReactNode; children: ReactNode }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription className="leading-relaxed">{description}</CardDescription>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

/** UnitLabel leads with the service or resource name; what it comes from is the line below. */
function UnitLabel({ htmlFor, name, detail }: { htmlFor: string; name: string; detail: string }) {
  return (
    <FieldContent className="w-48 flex-none">
      <FieldLabel htmlFor={htmlFor}>{name}</FieldLabel>
      <FieldDescription className="text-xs">{detail}</FieldDescription>
    </FieldContent>
  )
}

interface WorkspaceCardProps {
  control: Control<Form>
  templates: c.TemplateSummary[]
  loading: boolean
}

/** WorkspaceCard holds lo new's arguments: the template, the name and the branch word. */
export function WorkspaceCard({ control, templates, loading }: WorkspaceCardProps) {
  return (
    <Section
      title="Workspace"
      description="A workspace is a copy of a template with its own branches, ports and data, so it never steps on another one. Pick the template to copy and name the copy."
    >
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
                others stay on the default. Sources shows what each takes.
              </FieldDescription>
            </Field>
          )}
        />
      </FieldGroup>
    </Section>
  )
}

interface SourcesCardProps {
  template: c.TemplateSummary
  branches: c.RepoBranches[]
  control: Control<Form>
}

/** SourcesCard picks the code each service runs: a branch of its repo, or a checkout already on disk. */
export function SourcesCard({ template, branches, control }: SourcesCardProps) {
  return (
    <Section
      title="Sources"
      description={
        <>
          Which code each service runs. Pick one of its repo&apos;s branches, read from git, or type the path of a
          checkout you already have to run it as it is. Left alone, a service takes the branch the match finds, else{" "}
          {template.defaultRef || "the template's default"}; services of one repo share its branch.
        </>
      }
    >
      <FieldGroup>
        {branches.map((b) => (
          <Controller
            key={b.repo}
            control={control}
            name={`picks.${b.repo}`}
            render={({ field }) => (
              <Field orientation="horizontal">
                <UnitLabel htmlFor={`pick-${b.repo}`} name={b.services.join(", ")} detail={`repo ${b.repo}`} />
                <FieldContent>
                  <BranchPicker
                    id={`pick-${b.repo}`}
                    value={field.value ?? ""}
                    onChange={field.onChange}
                    branches={b.branches}
                    fallback={b.default || template.defaultRef}
                  />
                  {b.problem && <FieldError>{b.problem}</FieldError>}
                </FieldContent>
              </Field>
            )}
          />
        ))}
      </FieldGroup>
    </Section>
  )
}

/** SharedCard offers to share the services another workspace already runs on the same branch. */
export function SharedCard({ sharable, control }: { sharable: Sharable[]; control: Control<Form> }) {
  return (
    <Section
      title="Shared instances"
      description="A shared service runs once per branch, and every workspace on that branch uses it: less memory and one set of data, but a change made through one workspace shows in the others. Only services another workspace already runs on the branch this one takes are listed."
    >
      {sharable.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No other workspace of this template runs one of its services on the same branch, so each service gets its own
          copy.
        </p>
      ) : (
        <FieldGroup className="gap-4">
          {sharable.map((s) => (
            <Controller
              key={s.service.name}
              control={control}
              name={`shared.${s.service.name}`}
              render={({ field }) => (
                <Field orientation="horizontal">
                  <Checkbox
                    id={`shared-${s.service.name}`}
                    checked={field.value ?? s.service.shared}
                    onCheckedChange={(v) => {
                      field.onChange(v === true)
                    }}
                  />
                  <FieldContent>
                    <FieldLabel htmlFor={`shared-${s.service.name}`}>Share {s.service.name}</FieldLabel>
                    <FieldDescription className="text-xs">
                      repo {s.service.repo} · {whoRuns(s)}
                    </FieldDescription>
                  </FieldContent>
                </Field>
              )}
            />
          ))}
        </FieldGroup>
      )}
    </Section>
  )
}

/** IsolationCard decides where each resource keeps its data. */
export function IsolationCard({ template, control }: { template: c.TemplateSummary; control: Control<Form> }) {
  return (
    <Section
      title="Resource isolation"
      description="Where each resource keeps its data. Own instance runs a container of its own, fully apart. Database on a shared server gives the workspace its own database inside one server every workspace uses, lighter on memory."
    >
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
    </Section>
  )
}

/** ExtrasCard holds the env overrides and whether to start the workspace right away. */
export function ExtrasCard({ control }: { control: Control<Form> }) {
  return (
    <Section
      title="Env and start"
      description="Overrides change a service's env for this workspace only; the template stays as it is. Starting right away runs lo up once the workspace is created."
    >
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
    </Section>
  )
}
