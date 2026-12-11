import { Controller, type Control } from "react-hook-form"

import { cn } from "cn"

import { Segmented } from "@/components/segmented"
import { Field, FieldContent, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import type { Form } from "@/features/settings/utils/proxy-form"
import { useNarrow } from "@/hooks/use-narrow"
import { toasts, type Outcome } from "@/lib/toasts"

/**
 * SwitchField is a setting that is saved the moment its switch is flipped: onSet saves it, handing over the outcome to
 * show, a toast saying what it is now, on or off.
 */
export function SwitchField({
  id,
  label,
  checked,
  pending,
  messages,
  onSet,
  children,
}: {
  id: string
  label: string
  checked: boolean
  pending: boolean
  /** messages are what the toast says once saved, for off and for on. */
  messages: { off: string; on: string }
  onSet: (on: boolean, outcome: Outcome) => void
  /** children describe the setting. */
  children: React.ReactNode
}) {
  return (
    <Field orientation="horizontal">
      <Switch
        id={id}
        checked={checked}
        disabled={pending}
        onCheckedChange={(on) => {
          onSet(on, toasts(on ? messages.on : messages.off))
        }}
      />
      <FieldContent>
        <FieldLabel htmlFor={id}>{label}</FieldLabel>
        <FieldDescription>{children}</FieldDescription>
      </FieldContent>
    </Field>
  )
}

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
  // Options that carry an example do not fit side by side on a phone, so they stack there.
  const narrow = useNarrow()

  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <Field>
          <FieldLabel id={name}>{label}</FieldLabel>
          <Segmented
            aria-labelledby={name}
            orientation={narrow ? "vertical" : "horizontal"}
            className={cn(narrow && "w-full")}
            itemClassName="h-auto flex-col items-start gap-0.5 px-3 py-2 text-left"
            value={field.value}
            options={options.map((o) => ({
              value: o.value,
              label: (
                <>
                  <span className="flex items-center gap-1.5 font-medium">
                    {o.icon}
                    {o.label}
                  </span>
                  {o.example !== undefined && (
                    <code className="font-mono text-xs font-normal text-muted-foreground">{o.example}</code>
                  )}
                </>
              ),
            }))}
            onValueChange={field.onChange}
          />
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
