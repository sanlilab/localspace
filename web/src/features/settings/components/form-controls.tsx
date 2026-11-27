import { Controller, type Control } from "react-hook-form"

import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type { Form } from "@/features/settings/utils/proxy-form"

export interface ChoiceProps {
  control: Control<Form>
  name: "address" | "host" | "ip"
  label: string
  /** example shows what the option makes of a service booking of shop-a. */
  options: { value: string; label: string; icon?: React.ReactNode; example?: string }[]
  description: string
}

/** Choice is one of a few values as a row of toggles, labelled and described. */
export function Choice({ control, name, label, options, description }: ChoiceProps) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <Field>
          <FieldLabel id={name}>{label}</FieldLabel>
          <ToggleGroup
            type="single"
            variant="outline"
            aria-labelledby={name}
            value={field.value}
            onValueChange={(v) => {
              if (v !== "") {
                field.onChange(v)
              }
            }}
          >
            {options.map((o) => (
              <ToggleGroupItem
                key={o.value}
                value={o.value}
                className="h-auto flex-col items-start gap-0.5 px-3 py-2 text-left"
              >
                <span className="flex items-center gap-1.5 font-medium">
                  {o.icon}
                  {o.label}
                </span>
                {o.example !== undefined && (
                  <code className="font-mono text-xs font-normal text-muted-foreground">{o.example}</code>
                )}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <FieldDescription>{description}</FieldDescription>
        </Field>
      )}
    />
  )
}

export function PortField({
  control,
  name,
  label,
}: {
  control: Control<Form>
  name: "httpPort" | "httpsPort" | "dnsPort"
  label: string
}) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field, fieldState }) => (
        <Field data-invalid={fieldState.invalid}>
          <FieldLabel htmlFor={name}>{label}</FieldLabel>
          <Input
            id={name}
            type="number"
            inputMode="numeric"
            className="font-mono"
            aria-invalid={fieldState.invalid}
            value={field.value}
            onChange={(e) => {
              field.onChange(e.target.valueAsNumber)
            }}
            onBlur={field.onBlur}
          />
          <FieldError errors={[fieldState.error]} />
        </Field>
      )}
    />
  )
}
