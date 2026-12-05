import { Controller, type Control } from "react-hook-form"

import type * as c from "@/types/api"
import { TextField } from "@/components/text-field"
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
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
      <TextField
        control={control}
        name="name"
        label="Name"
        placeholder="shop-a"
        description="Used in URLs and container names; letters, digits, dots and dashes."
      />
      <TextField
        control={control}
        name="match"
        label="Match branches"
        placeholder="checkout-redesign"
        description="One word for a feature that spans repos: each repo takes its only branch whose name contains it, and the others stay on the default. The next step shows what each service takes."
      />
      <TextField
        control={control}
        name="context"
        label="Context"
        placeholder="ABC-123"
        description="A ticket key or another name that pairs this workspace with the workspaces of related repos. Empty uses the match word."
      />
    </FieldGroup>
  )
}
