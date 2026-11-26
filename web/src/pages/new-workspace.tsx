import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { getRouteApi, useNavigate } from "@tanstack/react-router"
import { Controller, useForm, useWatch, type Control } from "react-hook-form"
import { toast } from "sonner"
import { z } from "zod"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"

const route = getRouteApi("/new")

/** The template's own isolation choice, sent as no override. */
const byTemplate = "template"
const envLine = /^[^.=\s]+\.[^=\s]+=.*$/

const schema = z.object({
  template: z.string().min(1, "Pick a template"),
  // The core's workspace name rule (internal/core/workspace.go).
  name: z
    .string()
    .regex(
      /^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$/,
      "Letters, digits, dots, dashes and underscores; up to 63"
    ),
  match: z.string(),
  // Keyed by repo, resource and service; a field the user never touched has no entry.
  picks: z.record(z.string(), z.string().optional()),
  isolation: z.record(z.string(), z.string().optional()),
  shared: z.record(z.string(), z.boolean().optional()),
  env: z
    .string()
    .refine(
      (v) => lines(v).every((l) => envLine.test(l)),
      "One service.KEY=value per line"
    ),
  start: z.boolean(),
})

type Form = z.infer<typeof schema>

function lines(text: string) {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "")
}

/**
 * request turns the form into `lo new`'s request for the chosen template: only what differs from the template is
 * sent, and choices left from another template are dropped.
 */
function request(form: Form, template: c.TemplateSummary): c.NewRequest {
  const env: Record<string, Record<string, string>> = {}
  for (const line of lines(form.env)) {
    const [target, value] = [
      line.slice(0, line.indexOf("=")),
      line.slice(line.indexOf("=") + 1),
    ]
    const [service, key] = [
      target.slice(0, target.indexOf(".")),
      target.slice(target.indexOf(".") + 1),
    ]
    env[service] = { ...env[service], [key]: value }
  }

  const picks: Record<string, string> = {}
  for (const repo of template.repos) {
    const ref = form.picks[repo]?.trim()
    if (ref) {
      picks[repo] = ref
    }
  }

  const isolation: Record<string, c.Isolation> = {}
  for (const r of template.resources) {
    const choice = form.isolation[r.name]
    if (choice !== undefined && choice !== byTemplate) {
      isolation[r.name] = choice
    }
  }

  const share: string[] = []
  const own: string[] = []
  for (const s of template.services) {
    const shared = form.shared[s.name] ?? s.shared
    if (shared && !s.shared) {
      share.push(s.name)
    } else if (!shared && s.shared) {
      own.push(s.name)
    }
  }

  return {
    name: form.name,
    template: form.template,
    match: form.match.trim(),
    picks,
    isolation,
    share,
    own,
    env,
  }
}

export function NewWorkspacePage() {
  const search = route.useSearch()
  const navigate = useNavigate()
  const client = useQueryClient()
  const templates = useQuery({
    queryKey: keys.templates,
    queryFn: api.templates,
  })
  const usable = (templates.data ?? []).filter((t) => t.problems === 0)

  const form = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: {
      template: search.template ?? "",
      name: "",
      match: "",
      picks: {},
      isolation: {},
      shared: {},
      env: "",
      start: true,
    },
  })
  const chosen = useWatch({ control: form.control, name: "template" })
  const template = usable.find((t) => t.name === chosen)

  const create = useMutation({
    mutationFn: async (f: Form) => {
      if (template === undefined) {
        throw new Error("Pick a template")
      }

      const w = await api.create(request(f, template))
      if (f.start) {
        await api.up(w.name)
      }

      return w
    },
    onSuccess: (w, f) => {
      toast.success(f.start ? `${w.name} is up` : `${w.name} created`)
      void navigate({ to: "/workspaces/$name", params: { name: w.name } })
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.workspaces })
    },
  })

  return (
    <Card className="mx-auto w-full max-w-2xl">
      <CardHeader>
        <CardTitle>New workspace</CardTitle>
        <CardDescription>
          A copy of a template with its own sources, ports and data, as `lo
          new`.
        </CardDescription>
      </CardHeader>
      <form
        onSubmit={(e) => {
          void form.handleSubmit((f) => {
            create.mutate(f)
          })(e)
        }}
      >
        <CardContent className="flex flex-col gap-6">
          <FieldGroup>
            <Controller
              control={form.control}
              name="template"
              render={({ field, fieldState }) => (
                <Field data-invalid={fieldState.invalid}>
                  <FieldLabel htmlFor="template">Template</FieldLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger
                      id="template"
                      aria-invalid={fieldState.invalid}
                    >
                      <SelectValue
                        placeholder={
                          templates.isPending
                            ? "Loading templates"
                            : "Pick a template"
                        }
                      />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        {usable.map((t) => (
                          <SelectItem key={t.name} value={t.name}>
                            {t.name}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  {fieldState.error && (
                    <FieldError>{fieldState.error.message}</FieldError>
                  )}
                </Field>
              )}
            />
            <Controller
              control={form.control}
              name="name"
              render={({ field, fieldState }) => (
                <Field data-invalid={fieldState.invalid}>
                  <FieldLabel htmlFor="name">Name</FieldLabel>
                  <Input
                    id="name"
                    placeholder="shop-a"
                    aria-invalid={fieldState.invalid}
                    {...field}
                  />
                  {fieldState.error && (
                    <FieldError>{fieldState.error.message}</FieldError>
                  )}
                </Field>
              )}
            />
            <Controller
              control={form.control}
              name="match"
              render={({ field }) => (
                <Field>
                  <FieldLabel htmlFor="match">Match branches</FieldLabel>
                  <Input
                    id="match"
                    placeholder="checkout-redesign"
                    {...field}
                  />
                  <FieldDescription>
                    Takes each repo&apos;s only branch whose name contains this
                    word.
                  </FieldDescription>
                </Field>
              )}
            />
          </FieldGroup>
          {template && (
            <TemplateFields template={template} control={form.control} />
          )}
          <FieldGroup>
            <Controller
              control={form.control}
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
                  <FieldDescription>
                    One service.KEY=value per line, overriding the template.
                  </FieldDescription>
                  {fieldState.error && (
                    <FieldError>{fieldState.error.message}</FieldError>
                  )}
                </Field>
              )}
            />
            <Controller
              control={form.control}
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
                  <FieldLabel htmlFor="start">
                    Start it after creating it
                  </FieldLabel>
                </Field>
              )}
            />
          </FieldGroup>
          {create.error && (
            <Alert variant="destructive">
              <AlertTitle>Could not create the workspace</AlertTitle>
              <AlertDescription>{create.error.message}</AlertDescription>
            </Alert>
          )}
        </CardContent>
        <CardFooter className="mt-6 justify-end">
          <Button type="submit" disabled={create.isPending}>
            {create.isPending && <Spinner data-icon="inline-start" />}
            {create.isPending ? "Creating" : "Create"}
          </Button>
        </CardFooter>
      </form>
    </Card>
  )
}

/** TemplateFields are the choices a template offers: each repo's source, sharing and resource isolation. */
function TemplateFields({
  template,
  control,
}: {
  template: c.TemplateSummary
  control: Control<Form>
}) {
  return (
    <>
      <FieldSet>
        <FieldLegend>Sources</FieldLegend>
        <FieldDescription>
          A branch or checkout path per repo; empty takes the match, then{" "}
          {template.defaultRef || "the default"}.
        </FieldDescription>
        <FieldGroup>
          {template.repos.map((repo) => (
            <Controller
              key={repo}
              control={control}
              name={`picks.${repo}`}
              render={({ field }) => (
                <Field orientation="horizontal">
                  <FieldLabel htmlFor={`pick-${repo}`} className="w-40">
                    {repo}
                  </FieldLabel>
                  <Input
                    id={`pick-${repo}`}
                    placeholder={template.defaultRef}
                    {...field}
                    value={field.value ?? ""}
                  />
                </Field>
              )}
            />
          ))}
        </FieldGroup>
      </FieldSet>
      <FieldSet>
        <FieldLegend>Shared instances</FieldLegend>
        <FieldDescription>
          A shared service runs once per ref for every workspace that uses it.
        </FieldDescription>
        <FieldGroup className="gap-3">
          {template.services.map((s) => (
            <Controller
              key={s.name}
              control={control}
              name={`shared.${s.name}`}
              render={({ field }) => (
                <Field orientation="horizontal">
                  <Checkbox
                    id={`shared-${s.name}`}
                    checked={field.value ?? s.shared}
                    onCheckedChange={(v) => {
                      field.onChange(v === true)
                    }}
                  />
                  <FieldLabel htmlFor={`shared-${s.name}`}>
                    {s.name}{" "}
                    <span className="text-muted-foreground">({s.run})</span>
                  </FieldLabel>
                </Field>
              )}
            />
          ))}
        </FieldGroup>
      </FieldSet>
      {template.resources.length > 0 && (
        <FieldSet>
          <FieldLegend>Resource isolation</FieldLegend>
          <FieldGroup>
            {template.resources.map((r) => (
              <Controller
                key={r.name}
                control={control}
                name={`isolation.${r.name}`}
                render={({ field }) => (
                  <Field orientation="horizontal">
                    <FieldLabel
                      htmlFor={`isolation-${r.name}`}
                      className="w-40"
                    >
                      {r.name}{" "}
                      <span className="text-muted-foreground">({r.kind})</span>
                    </FieldLabel>
                    <Select
                      value={field.value ?? byTemplate}
                      onValueChange={field.onChange}
                    >
                      <SelectTrigger
                        id={`isolation-${r.name}`}
                        className="w-56"
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          <SelectItem value={byTemplate}>
                            As the template says
                          </SelectItem>
                          <SelectItem value="instance">Own instance</SelectItem>
                          <SelectItem value="database">
                            Database on a shared server
                          </SelectItem>
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  </Field>
                )}
              />
            ))}
          </FieldGroup>
        </FieldSet>
      )}
    </>
  )
}
