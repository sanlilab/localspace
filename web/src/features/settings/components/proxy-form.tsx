import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { GlobeIcon, NetworkIcon } from "lucide-react"
import { useEffect } from "react"
import { Controller, useForm, useWatch, type Control } from "react-hook-form"
import { toast } from "sonner"
import { z } from "zod"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { Button } from "@/components/ui/button"
import { Field, FieldContent, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

/** The domains offered at a click; any other DNS label can be typed. localhost alone needs no DNS server. */
const domains = ["lo", "test", "localhost", "localspace"]
const hosts = [
  { value: "{service}.{workspace}", label: "Service first" },
  { value: "{workspace}.{service}", label: "Workspace first" },
]

const port = z.number().int().min(1, "1 to 65535").max(65_535, "1 to 65535")
const schema = z.object({
  provider: z.string(),
  // address and ip come from toggles of known values; the server checks them too.
  address: z.string(),
  domain: z
    .string()
    .transform((d) => d.trim().replace(/^\.+/u, "").toLowerCase())
    .pipe(z.string().regex(/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/u, "One label such as lo or test, without dots")),
  host: z.string(),
  https: z.boolean(),
  ip: z.string(),
  httpPort: port,
  httpsPort: port,
  dnsPort: port,
})

type Form = z.input<typeof schema>

/** example is a public URL as the form's choices would make it, for a service booking of a workspace shop-a. */
export function example(p: Form, lanIp?: string) {
  if (p.address === "ip") {
    return `http://${p.ip === "lan" ? (lanIp ?? "192.168.1.20") : "127.0.0.1"}:20007`
  }

  const host = p.host.replace("{service}", "booking").replace("{workspace}", "shop-a")
  const domain = p.domain.trim().replace(/^\.+/u, "")

  return p.https ? `https://${host}.${domain}:${String(p.httpsPort)}` : `http://${host}.${domain}:${String(p.httpPort)}`
}

/**
 * Part is the share of the proxy settings a settings section edits: naming (public URLs), the DNS server's port, or
 * HTTPS. Every part saves the whole proxy section of config.yaml, so a save never loses another section's values.
 */
export type Part = "urls" | "dns" | "https"

/** ProxyForm edits a part of how public URLs reach services; saving rewrites the proxy section of config.yaml. */
export function ProxyForm({ settings, part = "urls" }: { settings: c.Settings; part?: Part }) {
  const client = useQueryClient()
  const form = useForm<Form>({ resolver: zodResolver(schema), defaultValues: settings.proxy })
  // What the form holds now, field by field over the saved settings, for the preview and the fields shown.
  const values: Form = { ...settings.proxy, ...useWatch({ control: form.control }) }

  // A save, or a change from the CLI, brings new settings: the form starts from them again.
  useEffect(() => {
    form.reset(settings.proxy)
  }, [form, settings.proxy])

  const save = useMutation({
    mutationFn: (p: c.ProxyConfig) => api.saveProxy(p),
    onSuccess: (s) => {
      client.setQueryData(keys.settings, s)
      toast.success(`Public URLs now look like ${s.example}`)
      void client.invalidateQueries({ queryKey: keys.workspaces })
      void client.invalidateQueries({ queryKey: keys.graph })
    },
    onError: (error) => {
      toast.error(error.message)
    },
  })

  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        void form.handleSubmit((f) => {
          save.mutate(schema.parse(f))
        })(e)
      }}
    >
      <FieldGroup>
        {part === "urls" && <URLFields control={form.control} values={values} lanIp={settings.dns.lanIp} />}
        {part === "dns" && <PortField control={form.control} name="dnsPort" label="DNS port" />}
        {part === "https" && <HTTPSFields control={form.control} />}
        {part !== "dns" && (
          <div className="rounded-lg bg-muted/50 px-3 py-2 text-sm">
            <span className="text-muted-foreground">A service booking of shop-a: </span>
            <code className="font-mono">{example(values, settings.dns.lanIp)}</code>
          </div>
        )}
      </FieldGroup>
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={!form.formState.isDirty}
          onClick={() => {
            form.reset(settings.proxy)
          }}
        >
          Reset
        </Button>
        <Button type="submit" disabled={!form.formState.isDirty || save.isPending}>
          {save.isPending && <Spinner data-icon="inline-start" />}
          Save
        </Button>
      </div>
    </form>
  )
}

/** URLFields name public URLs: by domain or by IP and port, and for domains the suffix, the order and the port. */
function URLFields({ control, values, lanIp }: { control: Control<Form>; values: Form; lanIp: string | undefined }) {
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
function HTTPSFields({ control }: { control: Control<Form> }) {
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

function DomainFields({ control, values }: { control: Control<Form>; values: Form }) {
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

function IPFields({ control, values, lanIp }: { control: Control<Form>; values: Form; lanIp: string | undefined }) {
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

interface ChoiceProps {
  control: Control<Form>
  name: "address" | "host" | "ip"
  label: string
  /** example shows what the option makes of a service booking of shop-a. */
  options: { value: string; label: string; icon?: React.ReactNode; example?: string }[]
  description: string
}

/** Choice is one of a few values as a row of toggles, labelled and described. */
function Choice({ control, name, label, options, description }: ChoiceProps) {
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

function PortField({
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
