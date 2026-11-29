import { GlobeIcon, NetworkIcon } from "lucide-react"
import { Controller, type Control } from "react-hook-form"

import { Field, FieldContent, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { Choice, PortField } from "@/features/settings/components/form-controls"
import { domains, example, hosts, type Form } from "@/features/settings/utils/proxy-form"

/** URLFields name public URLs: by domain or by IP and port, and for domains the suffix, the order and the port. */
export function URLFields({
  control,
  values,
  lanIp,
}: {
  control: Control<Form>
  values: Form
  lanIp: string | undefined
}) {
  return (
    <>
      <Choice
        control={control}
        name="address"
        label="Reach services by"
        options={[
          {
            value: "domain",
            label: "Domain names",
            icon: <GlobeIcon />,
            example: example({ ...values, address: "domain" }, lanIp),
          },
          {
            value: "ip",
            label: "IP and port",
            icon: <NetworkIcon />,
            example: example({ ...values, address: "ip" }, lanIp),
          },
        ]}
        description={
          values.address === "ip"
            ? "No proxy: every service answers at its own port."
            : "The proxy routes each name to its service, so every workspace gets its own URLs on one port."
        }
      />
      {values.address === "ip" ? (
        <IPFields control={control} values={values} lanIp={lanIp} />
      ) : (
        <DomainFields control={control} values={values} />
      )}
    </>
  )
}

/** HTTPSFields choose whether public URLs are HTTPS by default and the port the proxy serves HTTPS on. */
export function HTTPSFields({ control }: { control: Control<Form> }) {
  return (
    <>
      <Controller
        control={control}
        name="https"
        render={({ field }) => (
          <Field orientation="horizontal">
            <Switch id="https" checked={field.value} onCheckedChange={field.onChange} />
            <FieldContent>
              <FieldLabel htmlFor="https">HTTPS by default</FieldLabel>
              <FieldDescription>
                On by default: a domain other than localhost is a secure context only over HTTPS, which service workers,
                crypto and Secure cookies need. A template that sets https: decides for its own workspaces.
              </FieldDescription>
            </FieldContent>
          </Field>
        )}
      />
      <div className="grid gap-4 sm:grid-cols-3">
        <PortField control={control} name="httpsPort" label="HTTPS port" />
      </div>
    </>
  )
}

export function DomainFields({ control, values }: { control: Control<Form>; values: Form }) {
  return (
    <>
      <Controller
        control={control}
        name="domain"
        render={({ field, fieldState }) => (
          <Field data-invalid={fieldState.invalid}>
            <FieldLabel htmlFor="domain">Domain</FieldLabel>
            <div className="flex flex-wrap items-center gap-2">
              <ToggleGroup
                type="single"
                variant="outline"
                aria-label="Common domains"
                value={domains.includes(field.value) ? field.value : ""}
                onValueChange={(v) => {
                  if (v !== "") {
                    field.onChange(v)
                  }
                }}
              >
                {domains.map((d) => (
                  <ToggleGroupItem key={d} value={d}>
                    .{d}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
              <Input
                id="domain"
                className="w-40 font-mono"
                aria-invalid={fieldState.invalid}
                value={field.value}
                onChange={field.onChange}
                onBlur={field.onBlur}
              />
            </div>
            <FieldDescription>
              .localhost reaches this machine everywhere by itself. Any other domain needs localspace&apos;s DNS server
              and a one-time setup of your system, shown under DNS once you save.
            </FieldDescription>
            <FieldError errors={[fieldState.error]} />
          </Field>
        )}
      />
      <Choice
        control={control}
        name="host"
        label="Host names"
        options={hosts.map((h) => ({
          value: h.value,
          label: h.label,
          example: example({ ...values, host: h.value })
            .replace(/^https?:\/\//u, "")
            .replace(/:\d+$/u, ""),
        }))}
        description="The order of the service and the workspace in each name. Shared instances use the same order, with shared as their workspace."
      />
      <div className="grid gap-4 sm:grid-cols-3">
        <PortField control={control} name="httpPort" label="HTTP port" />
      </div>
    </>
  )
}

export function IPFields({
  control,
  values,
  lanIp,
}: {
  control: Control<Form>
  values: Form
  lanIp: string | undefined
}) {
  return (
    <Choice
      control={control}
      name="ip"
      label="Address"
      options={[
        { value: "loopback", label: "This machine", example: example({ ...values, ip: "loopback" }, lanIp) },
        { value: "lan", label: "Local network", example: example({ ...values, ip: "lan" }, lanIp) },
      ]}
      description="Local network publishes containers on the machine's LAN address too, so a phone or another computer can open them. Processes answer where they listen."
    />
  )
}
