import { Controller, type Control } from "react-hook-form"

import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Textarea } from "@/components/ui/textarea"
import type { Form } from "@/features/new-workspace/utils/form"

/** StartStep holds the env overrides and whether to start the workspace, or the several of a profile, right away. */
export function StartStep({ control, several }: { control: Control<Form>; several: boolean }) {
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
            <FieldLabel htmlFor="start">
              Start {several ? "them after creating them" : "it after creating it"}
            </FieldLabel>
          </Field>
        )}
      />
    </FieldGroup>
  )
}
