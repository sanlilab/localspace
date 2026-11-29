import type { ComponentProps, ReactNode } from "react"
import { Controller, type Control, type FieldValues, type Path } from "react-hook-form"

import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

type InputProps = Omit<ComponentProps<typeof Input>, "id" | "name" | "value" | "defaultValue" | "onChange" | "onBlur">

/**
 * TextField is a text input of a react-hook-form form with its label, an optional description and the error of its
 * value. The input takes the id of the field's name unless id says another; the rest of the props go to the input.
 */
export function TextField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  id = name,
  ...input
}: InputProps & {
  control: Control<T>
  name: Path<T>
  label: ReactNode
  description?: ReactNode
  id?: string
}) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={id}>{label}</FieldLabel>
          <Input id={id} aria-invalid={fieldState.invalid} {...input} {...field} />
          {description !== undefined && <FieldDescription>{description}</FieldDescription>}
          <FieldError errors={[fieldState.error]} />
        </Field>
      )}
    />
  )
}
