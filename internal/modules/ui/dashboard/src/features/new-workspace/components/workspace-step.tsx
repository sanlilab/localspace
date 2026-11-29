import { Controller, type Control } from "react-hook-form"

import type * as c from "@/types/api"
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import type { Form } from "@/features/new-workspace/utils/form"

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
